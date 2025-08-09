package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/y-moriya/koyo-doist/internal/config"
	"github.com/y-moriya/koyo-doist/internal/store"
	syncer "github.com/y-moriya/koyo-doist/internal/sync"
	td "github.com/y-moriya/koyo-doist/internal/todoist"
	yt "github.com/y-moriya/koyo-doist/internal/youtube"
)

const defaultDataDir = "./data"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "init":
		runInit(args)
	case "fetch":
		runFetch(args)
	case "pull":
		runPull(args)
	case "sync":
		runSync(args)
	case "ls":
		runLs(args)
	case "show":
		runShow(args)
	case "doctor":
		runDoctor(args)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println("koyo-doist - YouTube lives to Todoist sync CLI")
	fmt.Println("\nUsage:")
	fmt.Println("  koyo-doist <command> [options]")
	fmt.Println("\nCommands:")
	fmt.Println("  init    Initialize configuration")
	fmt.Println("  fetch   Fetch upcoming lives from YouTube and store locally")
	fmt.Println("  pull    Fetch upcoming lives then sync to Todoist (convenience)")
	fmt.Println("  sync    Sync local lives to Todoist")
	fmt.Println("  ls      List local lives")
	fmt.Println("  show    Show details for a live by videoId")
	fmt.Println("  doctor  Diagnose environment and settings")
}

func runPull(args []string) {
	// Combined: fetch then sync
	fs := flag.NewFlagSet("pull", flag.ExitOnError)
	var cfgPath string
	var dataDir string
	var channelID string
	var dryRun bool
	var verbose bool
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&dataDir, "data-dir", defaultDataDir, "data directory")
	fs.StringVar(&channelID, "channel-id", "", "YouTube channel ID (override)")
	fs.BoolVar(&dryRun, "dry-run", false, "do not write changes (no file writes, no Todoist changes)")
	fs.BoolVar(&verbose, "verbose", false, "verbose logging")
	_ = fs.Parse(args)

	_ = verbose // placeholder

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if dataDir == "" {
		dataDir = cfg.Storage.Dir
		if dataDir == "" {
			dataDir = defaultDataDir
		}
	}
	if channelID != "" {
		cfg.YouTube.ChannelIDs = []string{channelID}
	}

	apiKey, err := config.ResolveSecret(cfg.YouTube.APIKey)
	if err != nil {
		log.Fatalf("youtube api key: %v", err)
	}
	ytClient := yt.NewClient(apiKey)
	st := store.New(dataDir)

	// 1) fetch
	var created, updated int
	{
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		for _, ch := range cfg.YouTube.ChannelIDs {
			items, err := ytClient.FetchUpcoming(ctx, ch)
			if err != nil {
				log.Fatalf("fetch channel %s: %v", ch, err)
			}
			for _, it := range items {
				if dryRun {
					existing, _ := st.LoadLive(it.ChannelID, it.VideoID)
					if existing == nil {
						created++
					} else if !existing.EqualsShallow(&it) {
						updated++
					}
					continue
				}
				chg, err := st.SaveLive(&it)
				if err != nil {
					log.Fatalf("save %s: %v", it.VideoID, err)
				}
				switch chg {
				case store.ChangeCreated:
					created++
				case store.ChangeUpdated:
					updated++
				}
			}
		}
	}

	// 2) sync
	var syncLine string
	{
		token, err := config.ResolveSecret(cfg.Todoist.Token)
		if err != nil {
			log.Fatalf("todoist token: %v", err)
		}
		tdClient := td.NewClient(token)
		s := syncer.New(st, tdClient, cfg)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := s.Sync(ctx, syncer.Options{DryRun: dryRun})
		if err != nil {
			log.Fatal(err)
		}
		syncLine = fmt.Sprintf("sync(created=%d updated=%d closed=%d skipped=%d)", res.Created, res.Updated, res.Closed, res.Skipped)
	}

	if dryRun {
		fmt.Printf("pull (dry-run) done: fetch(created=%d updated=%d), %s\n", created, updated, syncLine)
	} else {
		fmt.Printf("pull done: fetch(created=%d updated=%d), %s\n", created, updated, syncLine)
	}
}

func commonDirs(configPath, dataDir string) (string, string, error) {
	// resolve config path default
	if configPath == "" {
		p, err := config.DefaultConfigPath()
		if err != nil {
			return "", "", err
		}
		configPath = p
	}
	if dataDir == "" {
		dataDir = defaultDataDir
	}
	return configPath, dataDir, nil
}

func runInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	var cfgPath string
	var dataDir string
	var channelID string
	var projectID string
	var label string
	var timezone string
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&dataDir, "data-dir", defaultDataDir, "data directory")
	fs.StringVar(&channelID, "channel-id", "", "YouTube channel ID")
	fs.StringVar(&projectID, "todoist-project-id", "", "Todoist project ID")
	fs.StringVar(&label, "todoist-label", "YouTube", "Todoist label for tasks")
	fs.StringVar(&timezone, "timezone", "Asia/Tokyo", "IANA timezone name")
	_ = fs.Parse(args)

	cfgPath, dataDir, err := commonDirs(cfgPath, dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if channelID == "" || projectID == "" {
		log.Fatal("--channel-id and --todoist-project-id are required")
	}
	// Create directories
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		log.Fatalf("failed to create config dir: %v", err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("failed to create data dir: %v", err)
	}

	cfg := config.Config{
		YouTube: config.YouTubeConfig{
			APIKey:     "env:YOUTUBE_API_KEY",
			ChannelIDs: []string{channelID},
		},
		Todoist: config.TodoistConfig{
			Token:     "env:TODOIST_TOKEN",
			ProjectID: projectID,
			Label:     label,
			Priority:  3,
		},
		Storage:  config.StorageConfig{Dir: dataDir},
		Timezone: timezone,
	}
	if err := config.Save(cfgPath, &cfg); err != nil {
		log.Fatalf("failed to save config: %v", err)
	}
	fmt.Printf("initialized config at %s\n", cfgPath)
}

func loadConfig(cfgPath string) (*config.Config, error) {
	if cfgPath == "" {
		p, err := config.DefaultConfigPath()
		if err != nil {
			return nil, err
		}
		cfgPath = p
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

func runFetch(args []string) {
	fs := flag.NewFlagSet("fetch", flag.ExitOnError)
	var cfgPath string
	var dataDir string
	var channelID string
	var dryRun bool
	var verbose bool
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&dataDir, "data-dir", defaultDataDir, "data directory")
	fs.StringVar(&channelID, "channel-id", "", "YouTube channel ID (override)")
	fs.BoolVar(&dryRun, "dry-run", false, "do not write changes")
	fs.BoolVar(&verbose, "verbose", false, "verbose logging")
	_ = fs.Parse(args)

	_ = verbose // placeholder for future slog level

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if dataDir == "" {
		dataDir = cfg.Storage.Dir
		if dataDir == "" {
			dataDir = defaultDataDir
		}
	}
	if channelID != "" {
		cfg.YouTube.ChannelIDs = []string{channelID}
	}
	apiKey, err := config.ResolveSecret(cfg.YouTube.APIKey)
	if err != nil {
		log.Fatalf("youtube api key: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := yt.NewClient(apiKey)
	st := store.New(dataDir)

	var created, updated int
	for _, ch := range cfg.YouTube.ChannelIDs {
		items, err := client.FetchUpcoming(ctx, ch)
		if err != nil {
			log.Fatalf("fetch channel %s: %v", ch, err)
		}
		for _, it := range items {
			if dryRun {
				// compare with existing
				existing, _ := st.LoadLive(it.ChannelID, it.VideoID)
				if existing == nil {
					created++
				} else if !existing.EqualsShallow(&it) {
					updated++
				}
				continue
			}
			chg, err := st.SaveLive(&it)
			if err != nil {
				log.Fatalf("save %s: %v", it.VideoID, err)
			}
			switch chg {
			case store.ChangeCreated:
				created++
			case store.ChangeUpdated:
				updated++
			}
		}
	}
	fmt.Printf("fetch done: created=%d updated=%d\n", created, updated)
}

func runSync(args []string) {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	var cfgPath string
	var dataDir string
	var dryRun bool
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&dataDir, "data-dir", defaultDataDir, "data directory")
	fs.BoolVar(&dryRun, "dry-run", false, "do not write changes to Todoist")
	_ = fs.Parse(args)

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if dataDir == "" {
		dataDir = cfg.Storage.Dir
		if dataDir == "" {
			dataDir = defaultDataDir
		}
	}
	token, err := config.ResolveSecret(cfg.Todoist.Token)
	if err != nil {
		log.Fatalf("todoist token: %v", err)
	}

	st := store.New(dataDir)
	client := td.NewClient(token)
	s := syncer.New(st, client, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := s.Sync(ctx, syncer.Options{DryRun: dryRun})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("sync done: created=%d updated=%d closed=%d skipped=%d\n", res.Created, res.Updated, res.Closed, res.Skipped)
}

func runLs(args []string) {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	var cfgPath string
	var dataDir string
	var status string
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&dataDir, "data-dir", defaultDataDir, "data directory")
	fs.StringVar(&status, "status", "any", "status filter: upcoming|live|completed|canceled|any")
	_ = fs.Parse(args)

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if dataDir == "" {
		dataDir = cfg.Storage.Dir
		if dataDir == "" {
			dataDir = defaultDataDir
		}
	}
	st := store.New(dataDir)
	items, err := st.ListLives()
	if err != nil {
		log.Fatal(err)
	}
	for _, it := range items {
		if status != "any" && string(it.Status) != status {
			continue
		}
		fmt.Printf("%s\t%s\t%s\n", it.VideoID, it.Status, it.Title)
	}
}

func runShow(args []string) {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	var cfgPath string
	var dataDir string
	var id string
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&dataDir, "data-dir", defaultDataDir, "data directory")
	fs.StringVar(&id, "id", "", "videoId")
	_ = fs.Parse(args)
	if id == "" {
		log.Fatal("--id is required")
	}
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if dataDir == "" {
		dataDir = cfg.Storage.Dir
		if dataDir == "" {
			dataDir = defaultDataDir
		}
	}
	st := store.New(dataDir)
	// channelId is unknown; scan for the file
	it, err := st.FindByVideoID(id)
	if err != nil {
		log.Fatal(err)
	}
	if it == nil {
		log.Fatal(errors.New("not found"))
	}
	b, _ := it.Marshal()
	fmt.Println(string(b))
}

func runDoctor(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	var cfgPath string
	fs.StringVar(&cfgPath, "config", "", "config file path")
	_ = fs.Parse(args)

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		fmt.Printf("config: ERROR (%v)\n", err)
	} else {
		fmt.Printf("config: OK (%s)\n", cfgPath)
		if _, err := config.ResolveSecret(cfg.YouTube.APIKey); err != nil {
			fmt.Printf("youtube api key: MISSING (%v)\n", err)
		} else {
			fmt.Println("youtube api key: OK")
		}
		if _, err := config.ResolveSecret(cfg.Todoist.Token); err != nil {
			fmt.Printf("todoist token: MISSING (%v)\n", err)
		} else {
			fmt.Println("todoist token: OK")
		}
		if cfg.Storage.Dir == "" {
			fmt.Printf("data dir: DEFAULT (%s)\n", defaultDataDir)
		} else {
			fmt.Printf("data dir: %s\n", cfg.Storage.Dir)
		}
	}
}

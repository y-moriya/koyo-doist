package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/y-moriya/koyo-doist/internal/model"
)

type Store struct {
	dir string
}

func New(dir string) *Store { return &Store{dir: dir} }

type Change int

const (
	ChangeNone Change = iota
	ChangeCreated
	ChangeUpdated
)

func (s *Store) livePath(channelID, videoID string) string {
	return filepath.Join(s.dir, "youtube", channelID, videoID+".json")
}

func (s *Store) LoadLive(channelID, videoID string) (*model.Live, error) {
	p := s.livePath(channelID, videoID)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var l model.Live
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) SaveLive(l *model.Live) (Change, error) {
	p := s.livePath(l.ChannelID, l.VideoID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return ChangeNone, err
	}
	var change Change = ChangeCreated
	if _, err := os.Stat(p); err == nil {
		// exists -> maybe update
		existing, err := s.LoadLive(l.ChannelID, l.VideoID)
		if err == nil && existing.EqualsShallow(l) {
			return ChangeNone, nil
		}
		change = ChangeUpdated
	}
	now := time.Now().UTC()
	if l.FetchedAt.IsZero() {
		l.FetchedAt = now
	}
	l.UpdatedAt = now
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return ChangeNone, err
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return ChangeNone, err
	}
	return change, nil
}

func (s *Store) ListLives() ([]model.Live, error) {
	root := filepath.Join(s.dir, "youtube")
	var out []model.Live
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var l model.Live
		if err := json.Unmarshal(b, &l); err != nil {
			return err
		}
		out = append(out, l)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].VideoID < out[j].VideoID })
	return out, nil
}

// FindByVideoID scans all lives and returns the first match.
func (s *Store) FindByVideoID(videoID string) (*model.Live, error) {
	items, err := s.ListLives()
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].VideoID == videoID {
			return &items[i], nil
		}
	}
	return nil, nil
}

// Mapping for Todoist integration

type Mapping struct {
	Items map[string]string `json:"items"` // videoId -> taskId
}

func (s *Store) mappingPath() string { return filepath.Join(s.dir, "mapping", "todoist.json") }

func (s *Store) LoadMapping() (*Mapping, error) {
	p := s.mappingPath()
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Mapping{Items: map[string]string{}}, nil
		}
		return nil, err
	}
	var m Mapping
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.Items == nil {
		m.Items = map[string]string{}
	}
	return &m, nil
}

func (s *Store) SaveMapping(m *Mapping) error {
	p := s.mappingPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func (s *Store) String() string { return fmt.Sprintf("Store(%s)", s.dir) }

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config represents application configuration.
type Config struct {
	YouTube  YouTubeConfig `json:"youtube"`
	Todoist  TodoistConfig `json:"todoist"`
	Storage  StorageConfig `json:"storage"`
	Timezone string        `json:"timezone"`
}

type YouTubeConfig struct {
	APIKey     string   `json:"api_key"`
	ChannelIDs []string `json:"channel_ids"`
}

type TodoistConfig struct {
	Token     string `json:"token"`
	ProjectID string `json:"project_id"`
	Label     string `json:"label"`
	Priority  int    `json:"priority"`
}

type StorageConfig struct {
	Dir string `json:"dir"`
}

func DefaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "koyo-doist", "config.json"), nil
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func Save(path string, c *Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return err
	}
	return nil
}

// ResolveSecret supports values like "env:VAR_NAME" to load from environment variables.
func ResolveSecret(v string) (string, error) {
	const prefix = "env:"
	if len(v) >= len(prefix) && v[:len(prefix)] == prefix {
		name := v[len(prefix):]
		if name == "" {
			return "", errors.New("empty env var name")
		}
		s := os.Getenv(name)
		if s == "" {
			return "", fmt.Errorf("environment variable %s not set", name)
		}
		return s, nil
	}
	return v, nil
}

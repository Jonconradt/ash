package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/Jonconradt/ash/internal/workspace"
)

// Config contains terminal preferences only. Ash settings are managed separately.
type Config struct {
	Command    string  `json:"command"` // empty = $SHELL, or Bash if unset
	FontSize   float64 `json:"font_size"`
	Scrollback int     `json:"scrollback_lines"`
}

func defaultConfig() Config {
	return Config{
		FontSize:   13,
		Scrollback: 5000,
	}
}

func configPath() string {
	if p := os.Getenv("ASH_TERMINAL_CONFIG"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		if dir := filepath.Dir(exe); dir != "" {
			// Prefer a file beside the binary when that directory looks
			// like the prototype checkout; fall back to cwd otherwise.
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return filepath.Join(dir, "ash-terminal.json")
			}
		}
	}
	return "ash-terminal.json"
}

func loadConfig() (Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(configPath())
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultConfig(), err
	}
	if cfg.FontSize <= 0 {
		cfg.FontSize = 13
	}
	if cfg.Scrollback <= 0 {
		cfg.Scrollback = 5000
	}
	return cfg, nil
}

func saveConfig(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), append(data, '\n'), 0o600)
}

func ashSettingsRoot() (string, error) {
	if err := workspace.ValidateBaseDirs(); err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return workspace.Root(home), nil
}

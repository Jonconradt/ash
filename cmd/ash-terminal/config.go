package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

func configPath() (string, error) {
	if p := os.Getenv("ASH_TERMINAL_CONFIG"); p != "" {
		if !filepath.IsAbs(p) {
			return "", errors.New("ASH_TERMINAL_CONFIG must be an absolute path")
		}
		return p, nil
	}
	if err := workspace.ValidateBaseDirs(); err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err == nil {
		return filepath.Join(workspace.Root(home), "ash-terminal.json"), nil
	}
	return "", fmt.Errorf("resolve terminal config path: %w", err)
}

func loadConfig() (Config, error) {
	cfg := defaultConfig()
	path, err := configPath()
	if err != nil {
		return cfg, err
	}
	rootDir, err := os.OpenRoot(filepath.Dir(path))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	defer func() { _ = rootDir.Close() }()
	file, err := rootDir.Open(filepath.Base(path))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return cfg, err
	}
	if !info.Mode().IsRegular() {
		return cfg, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(file)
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
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return workspace.WriteFileAtomically(path, append(data, '\n'), 0o600)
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

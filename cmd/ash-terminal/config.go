package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config is the prototype's own settings file (ash-terminal.json next to
// the working directory, or $ASH_TERMINAL_CONFIG). It deliberately does
// NOT read or write Jon's real ash configuration. No real API keys belong
// in this file during prototyping; the field exists so the UX is real.
type Config struct {
	Provider   string  `json:"provider"`
	Endpoint   string  `json:"endpoint"`
	Model      string  `json:"model"`
	APIKey     string  `json:"api_key"`
	Command    string  `json:"command"` // empty = ash if on PATH, else $SHELL
	FontSize   float64 `json:"font_size"`
	Scrollback int     `json:"scrollback_lines"`
}

const apiKeyPlaceholder = "sk-… (placeholder — do not commit a real key)"

// Providers ash supports: any OpenAI-compatible endpoint plus named ones.
var providers = []string{
	"OpenAI-compatible (custom endpoint)",
	"OpenAI", "Anthropic", "Google", "Mistral", "Cohere", "Groq",
	"xAI", "DeepSeek", "Together AI", "OpenRouter", "HuggingFace",
	"AWS Bedrock",
}

func defaultConfig() Config {
	return Config{
		Provider:   "OpenAI-compatible (custom endpoint)",
		Endpoint:   "http://localhost:11434/v1",
		Model:      "gemma4:31b-cloud",
		APIKey:     apiKeyPlaceholder,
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

func loadConfig() Config {
	cfg := defaultConfig()
	data, err := os.ReadFile(configPath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.FontSize <= 0 {
		cfg.FontSize = 13
	}
	if cfg.Scrollback <= 0 {
		cfg.Scrollback = 5000
	}
	return cfg
}

func saveConfig(cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), append(data, '\n'), 0o600)
}

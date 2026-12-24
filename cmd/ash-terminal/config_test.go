package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ASH_TERMINAL_CONFIG", filepath.Join(dir, "cfg.json"))
	cfg := defaultConfig()
	cfg.Provider = "Anthropic"
	cfg.Model = "test-model"
	if err := saveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got := loadConfig()
	if got.Provider != "Anthropic" || got.Model != "test-model" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	info, err := os.Stat(filepath.Join(dir, "cfg.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config file mode = %v, want 0600 (it may hold a key)", info.Mode().Perm())
	}
}

func TestCommandForConfigured(t *testing.T) {
	cfg := defaultConfig()
	cfg.Command = "ash --continue"
	name, args, _ := commandFor(cfg)
	if name != "ash" || len(args) != 1 || args[0] != "--continue" {
		t.Fatalf("got %q %v", name, args)
	}
}

func TestCommandForShellFallback(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	// ash is not expected on PATH in the test environment; if it is,
	// the label check still passes via the ash branch.
	name, _, label := commandFor(defaultConfig())
	if label != "ash" && name != "/bin/zsh" {
		t.Fatalf("unexpected fallback: %q (%s)", name, label)
	}
}

func TestSessionEnvOmitsPlaceholderKey(t *testing.T) {
	for _, e := range sessionEnv(defaultConfig()) {
		if len(e) > 12 && e[:12] == "ASH_API_KEY=" {
			t.Fatalf("placeholder key leaked into environment: %s", e)
		}
	}
}

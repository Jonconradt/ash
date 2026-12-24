package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Jonconradt/ash/internal/ashenv"
)

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ASH_TERMINAL_CONFIG", filepath.Join(dir, "cfg.json"))
	cfg := defaultConfig()
	cfg.Command = "bash --noprofile"
	if err := saveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got != cfg {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	info, err := os.Stat(filepath.Join(dir, "cfg.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestCommandForConfigured(t *testing.T) {
	cfg := defaultConfig()
	cfg.Command = "bash --noprofile"
	t.Setenv("SHELL", "/bin/zsh")
	got := commandFor(cfg)
	if got.name != "bash" || !slices.Equal(got.args, []string{"--noprofile"}) {
		t.Fatalf("custom tab command = %+v", got)
	}
}

func TestCommandForDefaultShell(t *testing.T) {
	for _, tt := range []struct{ shell, want string }{
		{"/bin/zsh", "/bin/zsh"},
		{"", "/bin/bash"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			t.Setenv("SHELL", tt.shell)
			got := commandFor(defaultConfig())
			if got.name != tt.want || !slices.Equal(got.args, []string{"-i"}) {
				t.Fatalf("default tab command = %+v, want %s -i", got, tt.want)
			}
		})
	}
}

func TestSaveAshSettingsUsesManagedEnvironment(t *testing.T) {
	xdg := t.TempDir()
	prefs := filepath.Join(t.TempDir(), "terminal.json")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("ASH_TERMINAL_CONFIG", prefs)
	a := newApp()
	a.loadAshSettings()
	a.provider.Set("openai")
	a.endpoint.Set("http://localhost:11434")
	a.model.Set("test-model")
	a.saveAshSettings()

	got, err := ashenv.LoadAI(filepath.Join(xdg, "ash"))
	if err != nil {
		t.Fatal(err)
	}
	want := ashenv.AISettings{Provider: "openai", Endpoint: "http://localhost:11434", Model: "test-model"}
	if got != want {
		t.Fatalf("managed environment = %+v, want %+v; status: %s", got, want, a.status.Get())
	}
	if _, err := os.Stat(prefs); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ash settings must not be written to terminal preferences: stat returned %v", err)
	}
}

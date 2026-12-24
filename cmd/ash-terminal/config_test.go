package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestConfigUsesAshWorkspace(t *testing.T) {
	t.Setenv("ASH_TERMINAL_CONFIG", "")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(xdg, "ash", "ash-terminal.json")
	if path != want {
		t.Fatalf("terminal config path = %q, want %q", path, want)
	}
	if err := saveConfig(defaultConfig()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("terminal config mode = %v, want 0600", info.Mode().Perm())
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

func TestTerminalSessionEnvRemovesInheritedBrokerState(t *testing.T) {
	t.Setenv("ASH_BROKER_SOCKET", "/tmp/stale.sock")
	t.Setenv("ASH_BROKER_TOKEN", "stale-token")
	t.Setenv("ASH_BROKER_PID", "123")
	t.Setenv("ASH_BROKER_CHECKED_VERSION", "stale")
	t.Setenv("ASH_BROKER_LEASE", "stale")
	t.Setenv("ASH_BROKER_ENDPOINT", "http://old.example")
	t.Setenv("ASH_SESSION_ID", "stale-session")
	t.Setenv("ASH_AI_ENDPOINT", "http://old.example")
	t.Setenv("ASH_AI_MODEL", "old-model")

	env := terminalSessionEnv()
	for _, forbidden := range inheritedAshSessionVariables {
		for _, entry := range env {
			name, _, _ := strings.Cut(entry, "=")
			if name == forbidden {
				t.Fatalf("terminal environment leaked stale %s", forbidden)
			}
		}
	}
	if !slices.Contains(env, "ASH_AI_ENDPOINT=http://old.example") ||
		!slices.Contains(env, "ASH_AI_MODEL=old-model") {
		t.Fatal("terminal environment should preserve manually configured ash settings")
	}
}

func TestPTYWinsizeRejectsOutOfRangeDimensions(t *testing.T) {
	for _, tt := range []struct{ cols, rows int }{
		{0, 24},
		{80, 0},
		{65536, 24},
		{80, 65536},
	} {
		if _, err := ptyWinsize(tt.cols, tt.rows); err == nil {
			t.Fatalf("ptyWinsize(%d, %d) succeeded", tt.cols, tt.rows)
		}
	}
	size, err := ptyWinsize(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if size.Cols != 80 || size.Rows != 24 {
		t.Fatalf("ptyWinsize = %+v", size)
	}
}

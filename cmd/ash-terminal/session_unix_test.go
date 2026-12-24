//go:build !windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Jonconradt/ash/internal/ashenv"
)

func TestDefaultTabUsesBashIntegration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "")
	t.Setenv("PATH", filepath.Join(home, ".local", "bin")+":/usr/bin:/bin")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("ASH_SESSION_ID", "terminal_test")
	root, err := ashSettingsRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := ashenv.SaveAI(root, ashenv.AISettings{
		Provider: "openai", Endpoint: "http://localhost:11434", Model: "terminal-test",
	}); err != nil {
		t.Fatal(err)
	}

	for _, file := range []struct{ asset, dest string }{
		{"rc-source-bash.sh", filepath.Join(home, ".bashrc")},
		{".ash_bashrc", filepath.Join(root, ".ash_bashrc")},
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", "internal", "app", "ash_bootstrap", file.asset))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file.dest, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ash := filepath.Join(home, ".local", "bin", "ash")
	if err := os.MkdirAll(filepath.Dir(ash), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ash, []byte("#!/bin/sh\nprintf '%s|%s|%s\\n' \"$1\" \"$ASH_AI_PROVIDER\" \"$ASH_AI_MODEL\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	sess, err := startSession(commandFor(defaultConfig()), 80, 24, func(data []byte) {
		_, _ = output.Write(data)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	if _, err := sess.Write([]byte("if declare -F ash >/dev/null; then ash integration-loaded; fi\nexit\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sess.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Bash did not exit")
	}
	if !strings.Contains(output.String(), "integration-loaded|openai|terminal-test") {
		t.Fatalf("tab did not use Bash's installed ash integration: %q", output.String())
	}
}

func TestIntegrationCommandFindsUserInstallWithoutShellPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("SHELL", "/bin/zsh")
	ash := filepath.Join(home, ".local", "bin", "ash")
	if err := os.MkdirAll(filepath.Dir(ash), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ash, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := integrationCommand()
	if err != nil {
		t.Fatal(err)
	}
	if got.name != ash || !slices.Equal(got.args, []string{"install", "--shell", "/bin/zsh", "--shell-integration"}) {
		t.Fatalf("ash setup command = %+v", got)
	}
}

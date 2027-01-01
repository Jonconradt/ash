package dev

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCargoAuditSync(t *testing.T) {
	t.Run("falls back to git", func(t *testing.T) {
		testCargoAuditSync(t, "printf '%s\\n' 'Usage: cargo audit [OPTIONS]'", "git clone")
	})
	t.Run("detects update-db in large help output", func(t *testing.T) {
		help := "exec awk 'BEGIN { print \"  update-db  Refresh advisory database\"; for (i = 0; i < 65536; i++) print \"  Other help text\" }'"
		testCargoAuditSync(t, help, "cargo audit update-db")
	})
}

func testCargoAuditSync(t *testing.T, help, want string) {
	t.Helper()
	script, err := filepath.Abs("cargo-audit-sync.sh")
	if err != nil {
		t.Fatal(err)
	}

	tempDir := t.TempDir()
	dbDir := filepath.Join(tempDir, "advisory-db")
	cacheDir := filepath.Join(tempDir, "cache")
	binDir := filepath.Join(tempDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cargo := filepath.Join(binDir, "cargo")
	cargoStub := "#!/bin/sh\nif [ \"$2\" = \"--help\" ]; then\n" + help + "\nelse\nprintf 'cargo %s\\n' \"$*\"\nfi\n"
	if err := os.WriteFile(cargo, []byte(cargoStub), 0o755); err != nil {
		t.Fatal(err)
	}

	git := filepath.Join(binDir, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\nif [ \"$1\" = clone ]; then echo 'git clone'; fi\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script)
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CARGO_ADVISORY_DB="+dbDir,
		"CARGO_ADVISORY_DB_URL=https://example.invalid/advisory-db.git",
		"XDG_CACHE_HOME="+cacheDir,
		"CARGO_AUDIT_FORCE_SYNC=1",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cargo-audit-sync.sh failed: %v\n%s", err, output)
	}
	if got := strings.TrimSpace(string(output)); got != want {
		t.Errorf("sync command = %q, want %q", got, want)
	}
}

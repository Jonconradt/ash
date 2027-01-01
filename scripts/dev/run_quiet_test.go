package dev

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunQuietWithoutSetsid(t *testing.T) {
	script, err := filepath.Abs("run-quiet.sh")
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	for _, name := range []string{"bash", "mktemp", "rm", "cat"} {
		source, err := exec.LookPath(name)
		if err != nil {
			t.Skipf("%s not found: %v", name, err)
		}
		if err := os.Symlink(source, filepath.Join(binDir, name)); err != nil {
			t.Fatal(err)
		}
	}
	command := "/bin/sh"
	if runtime.GOOS == "windows" {
		t.Skip("run-quiet.sh requires a POSIX shell")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script, "portable", command, "-c", "printf 'quiet failure\\n'; exit 7")
	cmd.Env = []string{"PATH=" + binDir, "TMPDIR=" + t.TempDir()}
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("run-quiet.sh succeeded for failing command")
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 7 {
		t.Fatalf("unexpected exit error: %v; output:\n%s", err, output)
	}
	if !strings.Contains(string(output), "quiet failure") {
		t.Fatalf("missing command output:\n%s", output)
	}
	if !strings.Contains(string(output), "FAILED (exit 7)") ||
		!strings.Contains(string(output), "----- portable output -----") ||
		!strings.Contains(string(output), "----- end portable output -----") {
		t.Fatalf("missing clear failure framing:\n%s", output)
	}
}

func TestRunQuietReportsSignaledCommand(t *testing.T) {
	script, err := filepath.Abs("run-quiet.sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script, "signaled", "/bin/sh", "-c", "kill -TERM $$")
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("run-quiet.sh succeeded for signaled command")
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 143 {
		t.Fatalf("unexpected exit error: %v; output:\n%s", err, output)
	}
	if !strings.Contains(string(output), "FAILED (exit 143") ||
		!strings.Contains(string(output), "signal SIGTERM") ||
		!strings.Contains(string(output), "----- signaled output -----") {
		t.Fatalf("missing signaled failure framing:\n%s", output)
	}
}

func TestRunQuietVerboseFailureDoesNotAddCapturedOutputBlock(t *testing.T) {
	script, err := filepath.Abs("run-quiet.sh")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script, "verbose", "/bin/sh", "-c", "printf 'streamed failure\\n'; exit 7")
	cmd.Env = append(os.Environ(), "V=1")
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("run-quiet.sh succeeded for failing command")
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 7 {
		t.Fatalf("unexpected exit error: %v; output:\n%s", err, output)
	}
	if !strings.Contains(string(output), "streamed failure") ||
		!strings.Contains(string(output), "FAILED (exit 7)") {
		t.Fatalf("missing streamed output or failure status:\n%s", output)
	}
	if strings.Contains(string(output), "no output captured") ||
		strings.Contains(string(output), "----- verbose output -----") {
		t.Fatalf("verbose failure duplicated or fabricated output:\n%s", output)
	}
}

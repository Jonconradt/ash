package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Jonconradt/ash/internal/workspace"
)

// session is one terminal tab's process attached to a PTY (Unix) or, later,
// a ConPTY (Windows). The UI layer only sees this interface, so the Windows
// implementation can slot in behind session_windows.go without UI changes.
type session interface {
	Write(p []byte) (int, error)
	Resize(cols, rows int) error
	Close() error
	Done() <-chan struct{}
}

type tabCommand struct {
	name  string
	args  []string
	label string
}

var inheritedAshSessionVariables = []string{
	"ASH_BROKER_SOCKET",
	"ASH_BROKER_TOKEN",
	"ASH_BROKER_PID",
	"ASH_BROKER_CHECKED_VERSION",
	"ASH_BROKER_LEASE",
	"ASH_BROKER_ENDPOINT",
	"ASH_SESSION_ID",
}

// terminalSessionEnv isolates GUI-created shells from broker state inherited
// through launch services or an existing terminal. Each tab then starts a
// broker for its own .ash_env and endpoint.
func terminalSessionEnv() []string {
	excluded := make(map[string]struct{}, len(inheritedAshSessionVariables))
	for _, name := range inheritedAshSessionVariables {
		excluded[name] = struct{}{}
	}
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		name, _, ok := strings.Cut(entry, "=")
		if ok {
			if _, stale := excluded[name]; stale {
				continue
			}
		}
		env = append(env, entry)
	}
	return append(env,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
	)
}

func commandFor(cfg Config) tabCommand {
	if parts := strings.Fields(cfg.Command); len(parts) != 0 {
		return tabCommand{parts[0], parts[1:], parts[0]}
	}
	shell := defaultShell()
	return tabCommand{shell, []string{"-i"}, filepath.Base(shell)}
}

func defaultShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/bash"
}

func integrationCommand() (tabCommand, error) {
	if runtime.GOOS == "windows" {
		return tabCommand{}, errSessionUnsupported
	}
	shell := defaultShell()
	switch filepath.Base(shell) {
	case "bash", "zsh", "fish":
	default:
		return tabCommand{}, fmt.Errorf("ash integration is not available for %s; use Bash, Zsh, or Fish", shell)
	}
	path, err := findAsh()
	if err != nil {
		return tabCommand{}, err
	}
	return tabCommand{path, []string{"install", "--shell", shell, "--shell-integration"}, "ash setup"}, nil
}

func findAsh() (string, error) {
	if path, err := exec.LookPath("ash"); err == nil {
		return path, nil
	}
	// Apps opened from the desktop may not inherit the shell's PATH.
	if home, err := os.UserHomeDir(); err == nil {
		for _, path := range []string{
			filepath.Join(workspace.DataRoot(home), "bin", "ash"),
			filepath.Join(home, ".local", "bin", "ash"),
		} {
			if resolved, err := exec.LookPath(path); err == nil {
				return resolved, nil
			}
		}
	}
	return "", fmt.Errorf("the ash executable was not found; install ash before enabling shell integration")
}

var errSessionUnsupported = fmt.Errorf("PTY sessions are not implemented on this platform yet (Windows needs a ConPTY implementation in session_windows.go)")

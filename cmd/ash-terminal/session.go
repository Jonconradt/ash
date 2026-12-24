package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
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

// commandFor decides what a new tab runs: the configured command if set,
// else `ash` if it is on PATH, else the user's shell. ash is a
// shell-integrated assistant, so running the shell and invoking ash inside
// it is also a first-class path; the Settings panel exposes the choice.
func commandFor(cfg Config) (name string, args []string, label string) {
	if strings.TrimSpace(cfg.Command) != "" {
		parts := strings.Fields(cfg.Command)
		return parts[0], parts[1:], parts[0]
	}
	if path, err := exec.LookPath("ash"); err == nil {
		return path, nil, "ash"
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}
	return shell, []string{"-l"}, shell
}

func sessionEnv(cfg Config) []string {
	env := os.Environ()
	env = append(env,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		// ash configuration, exported so an ash invoked in the tab picks up
		// the Settings panel values. Names are this prototype's convention;
		// map them to ash's real config once that surface is pinned down.
		"ASH_PROVIDER="+cfg.Provider,
		"ASH_MODEL="+cfg.Model,
		"ASH_ENDPOINT="+cfg.Endpoint,
	)
	if cfg.APIKey != "" && cfg.APIKey != apiKeyPlaceholder {
		env = append(env, "ASH_API_KEY="+cfg.APIKey)
	}
	return env
}

var errSessionUnsupported = fmt.Errorf("PTY sessions are not implemented on this platform yet (Windows needs a ConPTY implementation in session_windows.go)")

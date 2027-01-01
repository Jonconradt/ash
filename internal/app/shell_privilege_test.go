// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func interactiveShellTestCommand(ctx context.Context, shell string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, shell, args...)
	// Interactive shells can open /dev/tty even with all standard streams redirected.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

func TestShellPrivilegeCacheClearing(t *testing.T) {
	shells := []struct {
		name, asset, missingCommand string
	}{
		{"bash", "ash_bootstrap/.ash_bashrc", "command_not_found_handle question"},
		{"zsh", "ash_bootstrap/.ash_zshrc", "command_not_found_handler question"},
		{"fish", "ash_bootstrap/.ash_fish.fish", "fish_command_not_found question"},
	}
	cases := []struct {
		name, invocation, sudoExit, pkcheckExit, ashExit, want string
		noSudo, noPkcheck, run0                                bool
		status                                                 int
	}{
		{"explicit", `ash "hello world"`, "0", "0", "0", "sudo -k\npkcheck --revoke-temp\nash hello world\npkcheck --revoke-temp\n", false, false, false, 0},
		{"missing command", "", "0", "0", "0", "sudo -k\npkcheck --revoke-temp\nash -- question\npkcheck --revoke-temp\n", false, false, false, 0},
		{"ash fails", "ash prompt", "0", "0", "37", "sudo -k\npkcheck --revoke-temp\nash prompt\npkcheck --revoke-temp\n", false, false, false, 37},
		{"interrupted", "ash prompt", "0", "0", "signal", "sudo -k\npkcheck --revoke-temp\nash prompt\npkcheck --revoke-temp\n", false, false, false, 143},
		{"sudo fails", "ash prompt", "5", "0", "0", "sudo -k\npkcheck --revoke-temp\n", false, false, false, 5},
		{"polkit fails", "ash prompt", "0", "6", "0", "sudo -k\npkcheck --revoke-temp\npkcheck --revoke-temp\n", false, false, false, 6},
		{"missing tools", "ash prompt", "0", "0", "0", "ash prompt\n", true, true, false, 0},
		{"run0 without pkcheck", "ash prompt", "0", "0", "0", "sudo -k\n", false, true, true, 1},
	}
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, shell := range shells {
		t.Run(shell.name, func(t *testing.T) {
			shellPath, err := exec.LookPath(shell.name)
			if err != nil {
				t.Skipf("%s not available: %v", shell.name, err)
			}
			asset, err := readEmbeddedBootstrapAsset(shell.asset)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					if err := os.Symlink(shPath, filepath.Join(dir, "sh")); err != nil {
						t.Fatal(err)
					}
					for _, name := range []string{"sudo", "pkcheck", "ash", "run0"} {
						if (name == "sudo" && tc.noSudo) || (name == "pkcheck" && tc.noPkcheck) || (name == "run0" && !tc.run0) {
							continue
						}
						script := "#!/bin/sh\nprintf '%s %s\\n' " + name + " \"$*\" >> \"$ASH_TEST_CALLS\"\n"
						if name == "ash" {
							script += "if [ \"$ASH_TEST_ASH_EXIT\" = signal ]; then kill -TERM \"$PPID\"; exit 0; fi\n"
						}
						script += "exit \"$ASH_TEST_" + strings.ToUpper(name) + "_EXIT\"\n"
						if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
							t.Fatal(err)
						}
					}
					invocation := tc.invocation
					if invocation == "" {
						invocation = shell.missingCommand
					}
					logPath := filepath.Join(dir, "calls")
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					cmd := interactiveShellTestCommand(ctx, shellPath, "-ic", string(asset)+"\n"+invocation+"\n")
					cmd.Env = []string{"HOME=" + dir, "PATH=" + dir, "ASH_TEST_CALLS=" + logPath, "ASH_TEST_SUDO_EXIT=" + tc.sudoExit, "ASH_TEST_PKCHECK_EXIT=" + tc.pkcheckExit, "ASH_TEST_ASH_EXIT=" + tc.ashExit}
					output, err := cmd.CombinedOutput()
					status := 0
					if err != nil {
						var exitErr *exec.ExitError
						if !errors.As(err, &exitErr) {
							t.Fatal(err)
						}
						status = exitErr.ExitCode()
					}
					if status != tc.status {
						t.Fatalf("exit = %d, want %d; output = %s", status, tc.status, output)
					}
					calls, err := os.ReadFile(logPath)
					if err != nil {
						t.Fatal(err)
					}
					if string(calls) != tc.want {
						t.Fatalf("calls = %q, want %q; output = %s", calls, tc.want, output)
					}
				})
			}
		})
	}
}

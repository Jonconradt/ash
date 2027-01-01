// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestClassifyToolExit(t *testing.T) {
	tests := []struct {
		name      string
		command   string
		exitCode  int
		category  string
		action    string
		retryable bool
	}{
		{name: "success", command: "printf ok", exitCode: 0, category: "success", action: "none"},
		{name: "general failure", command: "false", exitCode: 1, category: "general_failure", action: "inspect"},
		{name: "usage", command: "curl bad", exitCode: 2, category: "usage_or_shell_error", action: "help", retryable: true},
		{name: "not executable", command: "script", exitCode: 126, category: "not_executable", action: "permission"},
		{name: "not found", command: "missing", exitCode: 127, category: "command_not_found", action: "diagnose"},
		{name: "grep no match", command: "grep needle file", exitCode: 1, category: "no_match", action: "none"},
		{name: "grep error", command: "grep needle file", exitCode: 2, category: "usage_or_error", action: "diagnose", retryable: true},
		{name: "diff differs", command: "diff a b", exitCode: 1, category: "files_differ", action: "none"},
		{name: "test false", command: "test -f missing", exitCode: 1, category: "condition_false", action: "none"},
		{name: "apt", command: "apt install foo", exitCode: 100, category: "apt_error", action: "diagnose", retryable: true},
		{name: "timeout", command: "timeout 5 sleep 30", exitCode: 124, category: "timeout", action: "diagnose", retryable: true},
		{name: "sysexits usage", command: "tool", exitCode: 64, category: "sysexits_usage", action: "help", retryable: true},
		{name: "sysexits permission", command: "tool", exitCode: 77, category: "sysexits_noperm", action: "permission"},
		{name: "sigterm", command: "sleep 30", exitCode: 143, category: "signal_term", action: "cancel_or_safe_retry"},
		{name: "sigkill", command: "worker", exitCode: 137, category: "signal_kill", action: "crash_or_resource"},
		{name: "sigpipe", command: "producer", exitCode: 141, category: "signal_pipe", action: "inspect", retryable: true},
		{name: "unknown signal", command: "worker", exitCode: 132, category: "unknown_signal", action: "inspect"},
		{name: "unknown code", command: "worker", exitCode: 79, category: "application_failure", action: "inspect"},
		{name: "ssh", command: "ssh host true", exitCode: 255, category: "ssh_failure", action: "diagnose", retryable: true},
		{name: "process error", command: "worker", exitCode: -1, category: "process_error", action: "inspect"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyToolExit(tt.command, tt.exitCode)
			if got.Category != tt.category || got.Action != tt.action || got.Retryable != tt.retryable {
				t.Fatalf("classifyToolExit(%q, %d) = %+v, want category=%q action=%q retryable=%t",
					tt.command, tt.exitCode, got, tt.category, tt.action, tt.retryable)
			}
			if tt.exitCode != 0 && got.Guidance == "" {
				t.Fatalf("classifyToolExit(%q, %d) returned no guidance", tt.command, tt.exitCode)
			}
		})
	}
}

func TestMaxAgents(t *testing.T) {
	t.Setenv(maxAgentsEnvName, "")
	if got := maxAgents(); got != defaultMaxAgents {
		t.Fatalf("maxAgents default = %d, want %d", got, defaultMaxAgents)
	}
	t.Setenv(maxAgentsEnvName, "3")
	if got := maxAgents(); got != 3 {
		t.Fatalf("maxAgents custom = %d, want 3", got)
	}
	for _, value := range []string{"0", "-1", "not-a-number"} {
		t.Setenv(maxAgentsEnvName, value)
		if got := maxAgents(); got != defaultMaxAgents {
			t.Fatalf("maxAgents(%q) = %d, want %d", value, got, defaultMaxAgents)
		}
	}
}

func TestGenerateChildSessionID(t *testing.T) {
	childID, err := generateChildSessionID("parent_01")
	if err != nil {
		t.Fatalf("generateChildSessionID error: %v", err)
	}
	parts := strings.Split(childID, ".")
	if len(parts) != 2 || parts[0] != "parent_01" || len(parts[1]) != 6 {
		t.Fatalf("unexpected child session ID: %q", childID)
	}
	for _, char := range parts[1] {
		if !strings.ContainsRune(childSessionAlphabet, char) {
			t.Fatalf("child suffix contains invalid character %q", char)
		}
	}
}

func TestAgentBudget(t *testing.T) {
	budget := newAgentBudget(2)
	if !budget.reserve() {
		t.Fatal("expected first reservation to succeed")
	}
	if !budget.reserve() {
		t.Fatal("expected first two reservations to succeed")
	}
	if budget.reserve() {
		t.Fatal("expected budget exhaustion")
	}
	budget.release()
	if !budget.reserve() {
		t.Fatal("expected released budget slot to be reusable")
	}
}

func TestAgentBudgetConcurrentReservations(t *testing.T) {
	budget := newAgentBudget(defaultMaxAgents)
	var group sync.WaitGroup
	var reserved atomic.Int32
	for range 32 {
		group.Go(func() {
			if budget.reserve() {
				reserved.Add(1)
			}
		})
	}
	group.Wait()
	if reserved.Load() != int32(defaultMaxAgents) {
		t.Fatalf("reserved %d agents, want %d", reserved.Load(), defaultMaxAgents)
	}
}

func TestChildAgentRejectsAshLaunchPaths(t *testing.T) {
	t.Setenv(childAgentEnvName, childAgentEnvValue)
	shim := localToolShim{allowlist: map[string]struct{}{"ash": {}, "crontab": {}}}

	for _, test := range []struct {
		name string
		tool string
		args map[string]any
	}{
		{name: "direct ash", tool: "run_unix_command", args: map[string]any{"command": "ash", "args": []any{"help"}}},
		{name: "pipeline ash", tool: "run_unix_pipeline", args: map[string]any{"pipeline": "printf hi | ash"}},
		{name: "future schedule", tool: "schedule_future_prompt", args: map[string]any{"prompt": "x", "when": "in 1 minute"}},
		{name: "recurring schedule", tool: "schedule_recurring_prompt", args: map[string]any{"prompt": "x", "cron": "0 0 * * *"}},
		{name: "job management", tool: "manage_recurring_jobs", args: map[string]any{"action": "list"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := shim.CallTool(context.Background(), test.tool, test.args)
			if !strings.Contains(result, "child agents cannot") {
				t.Fatalf("expected child restriction in result, got %q", result)
			}
		})
	}
}

func TestRunSubAgentCommand(t *testing.T) {
	origExecutable := osExecutable
	osExecutable = func() (string, error) { return "/bin/echo", nil }
	t.Cleanup(func() { osExecutable = origExecutable })
	t.Setenv("ASH_SESSION_ID", "parent")
	t.Setenv(childAgentEnvName, "")

	result := runSubAgentCommand(context.Background(), "child result", "parent.abc123")
	if !result.OK || result.ExitCode != 0 || !strings.Contains(result.Stdout, "child result") {
		t.Fatalf("unexpected sub-agent result: %+v", result)
	}
}

func TestRunSubAgentCommandTimeoutKillsProcessGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process-group test is Unix-specific")
	}
	scriptPath := filepath.Join(t.TempDir(), "fake-ash.sh")
	pidPath := filepath.Join(t.TempDir(), "child.pid")
	script := "#!/bin/sh\nsleep 30 &\nprintf '%s' \"$!\" > \"$PID_PATH\"\nwait\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake ash: %v", err)
	}
	origExecutable := osExecutable
	osExecutable = func() (string, error) { return scriptPath, nil }
	t.Cleanup(func() { osExecutable = origExecutable })
	t.Setenv("PID_PATH", pidPath)
	t.Setenv("ASH_AI_TIMEOUT", "5s")
	t.Setenv(childAgentEnvName, "")

	result := runSubAgentCommand(context.Background(), "ignored", "parent.abc123")
	if result.OK || !strings.Contains(result.Error, "timed out") {
		t.Fatalf("expected timeout result, got %+v", result)
	}
	pidBytes, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read child pid: %v", err)
	}
	pid, err := strconv.Atoi(string(pidBytes))
	if err != nil {
		t.Fatalf("parse child pid: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for processIsRunning(pid) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if processIsRunning(pid) {
		t.Fatalf("child process %d survived process-group termination", pid)
	}
}

func processIsRunning(pid int) bool {
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return false
		}
		fields := strings.Fields(string(data))
		return len(fields) > 2 && fields[2] != "Z"
	}
	return syscall.Kill(pid, 0) == nil
}

func toolNames(tools []toolDefinition) map[string]struct{} {
	names := make(map[string]struct{}, len(tools))
	for _, tool := range tools {
		names[tool.Function.Name] = struct{}{}
	}
	return names
}

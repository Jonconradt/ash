// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Jonconradt/ash/internal/localize"
)

type agentBudget struct {
	mu    sync.Mutex
	limit int
	used  int
}

func newAgentBudget(limit int) *agentBudget {
	if limit <= 0 {
		limit = defaultMaxAgents
	}
	return &agentBudget{limit: limit}
}

func (b *agentBudget) reserve() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used >= b.limit {
		return false
	}
	b.used++
	return true
}

func (b *agentBudget) release() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used > 0 {
		b.used--
	}
}

func isChildAgent() bool {
	return strings.TrimSpace(os.Getenv(childAgentEnvName)) == childAgentEnvValue
}

func hashForLog(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func isAshExecutableName(name string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(name)))
	return base == "ash" || base == "ash.exe"
}

func pipelineContainsAsh(args map[string]any) bool {
	pipeline, ok := toStringArg(args["pipeline"])
	if !ok {
		return false
	}
	for part := range strings.SplitSeq(pipeline, "|") {
		fields := strings.Fields(part)
		if len(fields) > 0 && isAshExecutableName(fields[0]) {
			return true
		}
	}
	return false
}

func withEnvironmentValues(values map[string]string) []string {
	keys := make(map[string]struct{}, len(values))
	for key := range values {
		keys[key] = struct{}{}
	}
	env := make([]string, 0, len(os.Environ())+len(values))
	for _, entry := range os.Environ() {
		key, _, found := strings.Cut(entry, "=")
		if found {
			if _, replace := keys[key]; replace {
				continue
			}
		}
		env = append(env, entry)
	}
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}

const childSessionAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func generateChildSessionID(parentID string) (string, error) {
	parentID = strings.TrimSpace(parentID)
	if !validSessionID(parentID) {
		return "", errors.New("parent SESSION_ID is invalid")
	}
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for i, value := range raw {
		raw[i] = childSessionAlphabet[int(value)%len(childSessionAlphabet)]
	}
	return parentID + "." + string(raw), nil
}

func validSessionID(value string) bool {
	return len(value) <= maxSessionIDLength && sessionIDPattern.MatchString(value)
}

func runSubAgentCommand(ctx context.Context, prompt, childID string) toolCommandResult {
	ashPath, err := osExecutable()
	if err != nil {
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: "executable lookup failed", EID: "J9QJ8y8p"}
	}
	commandCtx, cancel := context.WithTimeout(ctx, aiTimeout())
	defer cancel()
	cmd := execCommandContext(context.WithoutCancel(commandCtx), ashPath, prompt)
	configureProcessGroup(cmd)
	cmd.Env = withEnvironmentValues(map[string]string{
		sessionIDEnvName:  childID,
		childAgentEnvName: childAgentEnvValue,
		"ASH_VERBOSE":     "0",
	})
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return toolCommandResult{OK: false, Command: "run_sub_agent", ExitCode: -1, Error: err.Error(), EID: "J9QJ8y8p"}
	}
	processDone := make(chan struct{})
	go func() {
		select {
		case <-commandCtx.Done():
			terminateProcessTree(cmd)
		case <-processDone:
		}
	}()
	err = cmd.Wait()
	close(processDone)
	if commandCtx.Err() != nil {
		// The process may finish as the context expires; ensure the whole group is stopped.
		terminateProcessTree(cmd)
	}
	result := toolCommandResult{
		OK:      err == nil,
		Command: "run_sub_agent",
		Stdout:  truncateForToolOutput(stdout.String(), toolOutputLimit()),
		Stderr:  truncateForToolOutput(stderr.String(), toolOutputLimit()),
	}
	if err == nil {
		result.ExitCode = 0
		return result
	}
	if errors.Is(commandCtx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		result.ExitCode = -1
		result.Error = "sub-agent canceled"
		return result
	}
	if errors.Is(commandCtx.Err(), context.DeadlineExceeded) {
		result.ExitCode = -1
		result.Error = fmt.Sprintf("sub-agent timed out after %s", aiTimeout())
		return result
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		result.ExitCode = exitErr.ExitCode()
		result.Error = fmt.Sprintf("sub-agent exited with status %d", result.ExitCode)
		return result
	}
	result.ExitCode = -1
	result.Error = err.Error()
	return result
}

// runToolPipeline executes commands without a shell, connecting each stdout to the next stdin.
func runToolPipeline(ctx context.Context, commands [][]string, display string, timeout time.Duration, outputMax int) toolCommandResult {
	if len(commands) < 2 {
		return toolCommandResult{OK: false, Command: display, ExitCode: -1, Error: "pipeline commands must not be empty", EID: "8Q8QmB9t"}
	}
	if len(commands) > 16 {
		return toolCommandResult{OK: false, Command: display, ExitCode: -1, Error: "pipeline cannot contain more than 16 commands", EID: "8Q8QmB9t"}
	}

	sanitized := make([][]string, len(commands))
	for i, command := range commands {
		var err error
		sanitized[i], err = sanitizeCommandArgs(command)
		if err != nil {
			return toolCommandResult{OK: false, Command: display, ExitCode: -1, Error: err.Error(), EID: "nnbIek1C"}
		}
	}

	commandCtx, _, timeoutState, resetIdle, cleanup := startAdaptiveToolDeadline(ctx, timeout)
	defer cleanup()
	pipes := make([]struct{ reader, writer *os.File }, len(sanitized)-1)
	for i := range pipes {
		reader, writer, err := os.Pipe()
		if err != nil {
			return toolCommandResult{OK: false, Command: display, ExitCode: -1, Error: err.Error(), EID: "qQ4x4j9M"}
		}
		pipes[i] = struct{ reader, writer *os.File }{reader: reader, writer: writer}
	}
	// Fallback safety net only; the happy path closes every fd explicitly below
	// once both connected processes have started (see comment near Start()).
	defer func() {
		for _, pipe := range pipes {
			_ = pipe.reader.Close()
			_ = pipe.writer.Close()
		}
	}()

	processes := make([]*exec.Cmd, len(sanitized))
	for i, command := range sanitized {
		ensureManagedNodeForCalculator(command[0])
		// #nosec G204 -- command has passed sanitizeCommandArgs and executes without a shell.
		process := exec.CommandContext(commandCtx, command[0], command[1:]...)
		process.Env = managedRuntimeEnvironment()
		if i > 0 {
			process.Stdin = pipes[i-1].reader
		}
		if i < len(pipes) {
			process.Stdout = pipes[i].writer
		}
		process.Stderr = newAdaptiveActivityWriter(outputMax, resetIdle)
		processes[i] = process
	}
	consumerOutput := newAdaptiveActivityWriter(outputMax, resetIdle)
	processes[len(processes)-1].Stdout = consumerOutput
	started := make([]*exec.Cmd, 0, len(processes))
	for _, process := range processes {
		if err := process.Start(); err != nil {
			for _, startedProcess := range started {
				_ = startedProcess.Process.Kill()
			}
			for _, startedProcess := range started {
				_ = startedProcess.Wait()
			}
			return toolCommandResult{OK: false, Command: display, ExitCode: -1, Error: err.Error(), EID: "j7qQm8vN"}
		}
		started = append(started, process)
	}
	// exec duplicates each pipe fd into the connected children; the parent's own
	// copies must be closed now or the reading end of every pipe never sees EOF
	// (downstream stages that read to EOF, e.g. python3/grep/cat, hang until killed).
	for _, pipe := range pipes {
		_ = pipe.reader.Close()
		_ = pipe.writer.Close()
	}

	var waitErr error
	for i, process := range processes {
		if err := process.Wait(); err != nil && waitErr == nil {
			waitErr = err
		}
		if i < len(pipes) {
			_ = pipes[i].writer.Close()
		}
		if i > 0 {
			_ = pipes[i-1].reader.Close()
		}
	}
	if timeoutError := timeoutState.timeoutError(timeout); timeoutError != "" {
		return toolCommandResult{OK: false, Command: display, ExitCode: -1, Stderr: truncateForToolOutput(timeoutError, outputMax), Error: timeoutError, EID: "j7qQm8vN"}
	}
	if waitErr != nil {
		return toolCommandResult{OK: false, Command: display, ExitCode: pipelineExitCode(waitErr), Stderr: truncateForToolOutput(waitErr.Error(), outputMax), Error: waitErr.Error(), EID: "j7qQm8vN"}
	}

	return toolCommandResult{OK: true, Command: display, ExitCode: 0, Stdout: truncateForToolOutput(consumerOutput.String(), outputMax)}
}

func sanitizeCommandArgs(command []string) ([]string, error) {
	if len(command) == 0 || strings.TrimSpace(command[0]) == "" {
		return nil, errors.New("pipeline command must have a non-empty executable")
	}

	sanitized := append([]string(nil), command...)
	if slices.ContainsFunc(sanitized, isBlockedArgument) {
		return nil, errors.New("argument contains blocked shell control pattern")
	}
	return sanitized, nil
}

func pipelineExitCode(err error) int {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode()
	}
	return -1
}

type exitRecovery struct {
	Category  string
	Action    string
	Retryable bool
	Guidance  string
}

func classifyToolExit(command string, exitCode int) exitRecovery {
	if exitCode == -1 {
		return exitRecovery{"process_error", "inspect", false, localize.Text("exit.guidance.process_error")}
	}
	if exitCode == 0 {
		return exitRecovery{"success", "none", false, ""}
	}

	base := ""
	fields := strings.Fields(command)
	if len(fields) > 0 {
		base = filepath.Base(fields[0])
	}

	switch base {
	case "test", "[":
		if exitCode == 1 {
			return exitRecovery{"condition_false", "none", false, localize.Text("exit.guidance.condition_false")}
		}
	case "grep":
		if exitCode == 1 {
			return exitRecovery{"no_match", "none", false, localize.Text("exit.guidance.no_match")}
		}
		if exitCode == 2 {
			return exitRecovery{"usage_or_error", "diagnose", true, localize.Text("exit.guidance.grep_error")}
		}
	case "diff", "cmp":
		if exitCode == 1 {
			return exitRecovery{"files_differ", "none", false, localize.Text("exit.guidance.files_differ")}
		}
		if exitCode == 2 {
			return exitRecovery{"io_or_usage_error", "diagnose", true, localize.Text("exit.guidance.diff_error")}
		}
	case "timeout":
		if exitCode == 124 {
			return exitRecovery{"timeout", "diagnose", true, localize.Text("exit.guidance.timeout_elapsed")}
		}
		if exitCode == 125 {
			return exitRecovery{"timeout_failed", "diagnose", false, localize.Text("exit.guidance.timeout_failed")}
		}
	case "apt", "apt-get":
		if exitCode == 100 {
			return exitRecovery{"apt_error", "diagnose", true, localize.Text("exit.guidance.apt_error")}
		}
	case "ssh":
		if exitCode == 255 {
			return exitRecovery{"ssh_failure", "diagnose", true, localize.Text("exit.guidance.ssh_failure")}
		}
	}

	switch exitCode {
	case 1:
		return exitRecovery{"general_failure", "inspect", false, localize.Text("exit.guidance.general_failure")}
	case 2:
		return exitRecovery{"usage_or_shell_error", "help", true, localize.Text("exit.guidance.usage")}
	case 126:
		return exitRecovery{"not_executable", "permission", false, localize.Text("exit.guidance.not_executable")}
	case 127:
		return exitRecovery{"command_not_found", "diagnose", false, localize.Text("exit.guidance.command_not_found")}
	case 124:
		return exitRecovery{"timeout", "diagnose", true, localize.Text("exit.guidance.timeout_elapsed")}
	case 125:
		return exitRecovery{"timeout_failed", "diagnose", false, localize.Text("exit.guidance.timeout_failed")}
	case 100:
		return exitRecovery{"apt_error", "diagnose", true, localize.Text("exit.guidance.apt_error")}
	case 255:
		return exitRecovery{"ssh_or_application_failure", "diagnose", true, localize.Text("exit.guidance.unknown_255")}
	}

	if exitCode >= 64 && exitCode <= 78 {
		names := map[int]string{
			64: "EX_USAGE", 65: "EX_DATAERR", 66: "EX_NOINPUT", 67: "EX_NOUSER",
			68: "EX_NOHOST", 69: "EX_UNAVAILABLE", 70: "EX_SOFTWARE",
			71: "EX_OSERR", 72: "EX_OSFILE", 73: "EX_CANTCREAT",
			74: "EX_IOERR", 75: "EX_TEMPFAIL", 76: "EX_PROTOCOL",
			77: "EX_NOPERM", 78: "EX_CONFIG",
		}
		name := names[exitCode]
		retryable := false
		switch exitCode {
		case 64, 65, 69, 75:
			retryable = true
		}
		action := "inspect"
		switch exitCode {
		case 64, 65:
			action = "help"
		case 77:
			action = "permission"
		}
		guidanceKey := "exit.guidance.sysexits"
		guidance := localize.Format(guidanceKey, []any{name, exitCode})
		return exitRecovery{"sysexits_" + strings.ToLower(strings.TrimPrefix(name, "EX_")), action, retryable, guidance}
	}

	if exitCode >= 129 && exitCode <= 255 {
		signalNumber := exitCode - 128
		signals := map[int]string{
			1: "SIGHUP", 2: "SIGINT", 3: "SIGQUIT", 6: "SIGABRT",
			9: "SIGKILL", 11: "SIGSEGV", 13: "SIGPIPE", 15: "SIGTERM",
		}
		if signalName, ok := signals[signalNumber]; ok {
			key := "exit.guidance.signal." + strings.ToLower(strings.TrimPrefix(signalName, "SIG"))
			retryable := signalName == "SIGPIPE"
			action := "inspect"
			if signalName == "SIGHUP" || signalName == "SIGINT" || signalName == "SIGTERM" {
				retryable = false
				action = "cancel_or_safe_retry"
			}
			if signalName == "SIGKILL" || signalName == "SIGSEGV" {
				action = "crash_or_resource"
			}
			return exitRecovery{"signal_" + strings.ToLower(strings.TrimPrefix(signalName, "SIG")), action, retryable, localize.Text(key)}
		}
		return exitRecovery{"unknown_signal", "inspect", false, localize.Format("exit.guidance.unknown_signal", []any{signalNumber, exitCode})}
	}

	return exitRecovery{"application_failure", "inspect", false, localize.Format("exit.guidance.application_failure", []any{exitCode})}
}

func decorateToolCommandResult(result *toolCommandResult) {
	recovery := classifyToolExit(result.Command, result.ExitCode)
	result.Category = recovery.Category
	result.Action = recovery.Action
	result.Retryable = recovery.Retryable
	result.Guidance = recovery.Guidance

	if result.ExitCode >= 0 && (recovery.Action == "help" || result.ExitCode == 126 || result.ExitCode == 127) {
		result.Diagnostic = collectExitDiagnostic(result.Command)
	}
}

func collectExitDiagnostic(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 || len(fields) > 64 {
		return ""
	}
	name := filepath.Base(fields[0])
	if name == "" || name == "." || name == ".." {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// #nosec G204 -- name is filepath.Base of an allowlisted command; no shell is used and --help is fixed.
	helpCmd := exec.CommandContext(ctx, name, "--help")
	output, err := helpCmd.CombinedOutput()
	if err == nil || len(output) > 0 {
		text := truncateForToolOutput(string(output), 4096)
		text = strings.TrimSpace(text)
		if text != "" {
			return text
		}
	}

	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// #nosec G204 -- man is fixed and name is filepath.Base of an allowlisted command; no shell is used.
	manCmd := exec.CommandContext(ctx, "man", name)
	output, err = manCmd.CombinedOutput()
	if err == nil || len(output) > 0 {
		return truncateForToolOutput(strings.TrimSpace(string(output)), 4096)
	}
	return ""
}

// isInteractiveStdin reports whether stdin is connected to a terminal device.
func isInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

const adaptiveToolHardTimeout = 60 * time.Second

type adaptiveToolTimeoutState struct {
	reason atomic.Int32
}

func (s *adaptiveToolTimeoutState) idle() {
	s.reason.CompareAndSwap(0, 1)
}

func (s *adaptiveToolTimeoutState) hard() {
	s.reason.CompareAndSwap(0, 2)
}

func (s *adaptiveToolTimeoutState) timeoutError(idleTimeout time.Duration) string {
	switch s.reason.Load() {
	case 1:
		return fmt.Sprintf("command became idle for %s", idleTimeout)
	case 2:
		return fmt.Sprintf("command timed out after %s", adaptiveToolHardTimeout)
	default:
		return ""
	}
}

type adaptiveActivityWriter struct {
	mu        sync.Mutex
	output    bytes.Buffer
	limit     int
	resetIdle func()
	truncated bool
}

func newAdaptiveActivityWriter(limit int, resetIdle func()) *adaptiveActivityWriter {
	return &adaptiveActivityWriter{limit: limit, resetIdle: resetIdle}
}

func (w *adaptiveActivityWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	if w.limit <= 0 || w.output.Len() < w.limit {
		remaining := len(p)
		if w.limit > 0 && w.output.Len()+remaining > w.limit {
			remaining = w.limit - w.output.Len()
		}
		if remaining > 0 {
			_, _ = w.output.Write(p[:remaining])
		}
	}
	if w.limit > 0 && w.output.Len()+len(p) > w.limit {
		w.truncated = true
	}
	w.mu.Unlock()
	w.resetIdle()
	return len(p), nil
}

func (w *adaptiveActivityWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	value := w.output.String()
	if w.truncated {
		return value + "\n...truncated..."
	}
	return value
}

func startAdaptiveToolDeadline(ctx context.Context, idleTimeout time.Duration) (context.Context, context.CancelFunc, *adaptiveToolTimeoutState, func(), func()) {
	commandCtx, cancel := context.WithCancel(ctx)
	state := &adaptiveToolTimeoutState{}

	hardTimeout := adaptiveToolHardTimeout
	idleTimer := time.AfterFunc(idleTimeout, func() {
		state.idle()
		cancel()
	})
	hardTimer := time.AfterFunc(hardTimeout, func() {
		state.hard()
		cancel()
	})

	resetIdle := func() {
		idleTimer.Reset(idleTimeout)
	}
	cleanup := func() {
		idleTimer.Stop()
		hardTimer.Stop()
		cancel()
	}
	return commandCtx, cancel, state, resetIdle, cleanup
}

// readAllPromptFromStdin reads all available stdin data as prompt text.
func readAllPromptFromStdin() (string, error) {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// runToolCommandWithInput executes a command with optional stdin and returns its captured result.
func runToolCommandWithInput(ctx context.Context, name string, args []string, stdin string, timeout time.Duration, outputMax int) toolCommandResult {
	commandCtx, _, timeoutState, resetIdle, cleanup := startAdaptiveToolDeadline(ctx, timeout)
	defer cleanup()

	ensureManagedNodeForCalculator(name)
	cmd := execCommandContext(commandCtx, name, args...)
	cmd.Env = managedRuntimeEnvironment()
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	stdout := newAdaptiveActivityWriter(outputMax, resetIdle)
	stderr := newAdaptiveActivityWriter(outputMax, resetIdle)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	result := toolCommandResult{
		OK:      err == nil,
		Command: strings.TrimSpace(strings.Join(append([]string{name}, args...), " ")),
		Stdout:  truncateForToolOutput(stdout.String(), outputMax),
		Stderr:  truncateForToolOutput(stderr.String(), outputMax),
	}
	if err == nil {
		result.ExitCode = 0
		return result
	}

	if timeoutError := timeoutState.timeoutError(timeout); timeoutError != "" {
		result.ExitCode = -1
		result.Error = timeoutError
		return result
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		result.ExitCode = exitErr.ExitCode()
		result.Error = fmt.Sprintf("command exited with status %d", result.ExitCode)
		return result
	}
	if errors.Is(commandCtx.Err(), context.DeadlineExceeded) {
		result.ExitCode = -1
		result.Error = fmt.Sprintf("command timed out after %s", timeout)
		return result
	}
	result.ExitCode = -1
	result.Error = err.Error()
	return result
}

// runToolCommand executes a command and returns its captured result, including output and any error details.
func runToolCommand(ctx context.Context, name string, args []string, timeout time.Duration, outputMax int) toolCommandResult {
	commandCtx, _, timeoutState, resetIdle, cleanup := startAdaptiveToolDeadline(ctx, timeout)
	defer cleanup()

	ensureManagedNodeForCalculator(name)
	cmd := execCommandContext(commandCtx, name, args...)
	cmd.Env = managedRuntimeEnvironment()
	stdout := newAdaptiveActivityWriter(outputMax, resetIdle)
	stderr := newAdaptiveActivityWriter(outputMax, resetIdle)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	result := toolCommandResult{
		OK:      err == nil,
		Command: strings.TrimSpace(strings.Join(append([]string{name}, args...), " ")),
		Stdout:  truncateForToolOutput(stdout.String(), outputMax),
		Stderr:  truncateForToolOutput(stderr.String(), outputMax),
	}

	if err == nil {
		result.ExitCode = 0
		return result
	}

	if timeoutError := timeoutState.timeoutError(timeout); timeoutError != "" {
		result.ExitCode = -1
		result.Error = timeoutError
		return result
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		result.ExitCode = exitErr.ExitCode()
		result.Error = fmt.Sprintf("command exited with status %d", result.ExitCode)
		return result
	}

	if errors.Is(commandCtx.Err(), context.DeadlineExceeded) {
		result.ExitCode = -1
		result.Error = fmt.Sprintf("command timed out after %s", timeout)
		return result
	}

	result.ExitCode = -1
	result.Error = err.Error()
	return result
}

// truncateForToolOutput truncates tool output to the configured maximum length while preserving the tail of the content.
func truncateForToolOutput(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max] + "\n...truncated..."
}

// toStringArg returns the supplied value as a string when it is already a string.
func toStringArg(value any) (string, bool) {
	v, ok := value.(string)
	if !ok {
		return "", false
	}
	return v, true
}

// toStringSliceArg converts a tool argument value into a slice of strings when it is an array of strings.
func toStringSliceArg(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}

	raw, ok := value.([]any)
	if !ok {
		return nil, errors.New("args must be an array of strings")
	}

	out := make([]string, 0, len(raw))
	for _, item := range raw {
		v, ok := item.(string)
		if !ok {
			return nil, errors.New("args must be an array of strings")
		}
		if v == "" {
			continue
		}
		out = append(out, v)
	}

	return out, nil
}

func toCommandArgSlice(value any) ([]string, error) {
	args, err := toStringSliceArg(value)
	if err == nil {
		return args, nil
	}

	raw, ok := value.([]any)
	if !ok || len(raw) != 1 {
		return nil, err
	}
	nested, ok := raw[0].([]any)
	if !ok {
		return nil, err
	}
	return toStringSliceArg(nested)
}

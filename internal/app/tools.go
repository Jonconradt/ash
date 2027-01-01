// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type mcpToolShim interface {
	ListTools() []toolDefinition
	CallTool(ctx context.Context, name string, args map[string]any) string
}

type localToolShim struct {
	allowlist  map[string]struct{}
	agents     *agentBudget
	historyKey string
}

const (
	defaultHistoryToolPrompts  = 5
	historyToolMaxReturned     = 20
	historyToolTruncateBytes   = 4096
	historyToolMaxPromptsInput = 100
)

// ListTools returns the tool definitions exposed to the AI client by the local shim.
func (s localToolShim) ListTools() []toolDefinition {
	runUnixDescription := "Run a single allowlisted Unix executable with direct args and no shell expansion. For pipelines such as copying ls output to the clipboard, use run_unix_pipeline"
	allowed := sortedAllowlist(s.allowlist)
	if len(allowed) > 0 {
		runUnixDescription += ". Allowlisted executables: " + strings.Join(allowed, ", ")
	}

	tools := []toolDefinition{
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "run_unix_command",
				Description: runUnixDescription,
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"command": map[string]any{
							"type":        "string",
							"description": "Executable name to run (must be allowlisted)",
						},
						"args": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "string",
							},
							"description": "Direct argv passed to the executable; a single accidentally nested string array is also accepted",
						},
					},
					"required": []string{"command"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "run_unix_pipeline",
				Description: "Run a pipeline of 2 to 16 allowlisted Unix executables without a shell; use this for operations such as ls | grep pattern | pbcopy",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pipeline": map[string]any{
							"type":        "string",
							"description": "Two to sixteen allowlisted commands separated by |, for example ls | grep pattern | pbcopy",
						},
					},
					"required": []string{"pipeline"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "schedule_future_prompt",
				Description: "Schedule one future ash invocation with a prompt using a user launchd LaunchAgent; accepts common offsets like '2 minutes from now'",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"prompt": map[string]any{
							"type":        "string",
							"description": "Prompt text to run later",
						},
						"when": map[string]any{
							"type":        "string",
							"description": "Future schedule string such as 'now + 5 minutes', 'in 10 minutes', or RFC3339 datetime",
						},
						"cwd": map[string]any{
							"type":        "string",
							"description": "Optional working directory for the scheduled invocation",
						},
					},
					"required": []string{"prompt", "when"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "schedule_recurring_prompt",
				Description: "Schedule a recurring ash invocation with a cron expression",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"prompt": map[string]any{
							"type":        "string",
							"description": "Prompt text to run on schedule",
						},
						"cron": map[string]any{
							"type":        "string",
							"description": "Cron expression (5 fields) or @weekly/@daily style macro",
						},
						"cwd": map[string]any{
							"type":        "string",
							"description": "Optional working directory for the scheduled invocation",
						},
						"purpose": map[string]any{
							"type":        "string",
							"description": "Optional purpose text for job explain output",
						},
					},
					"required": []string{"prompt", "cron"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "manage_recurring_jobs",
				Description: "List, cancel, modify, or explain recurring ash cron jobs",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"action": map[string]any{
							"type":        "string",
							"description": "One of list|cancel|modify|explain",
						},
						"id": map[string]any{
							"type":        "string",
							"description": "Recurring job id (required for cancel/modify/explain single job)",
						},
						"cron": map[string]any{
							"type":        "string",
							"description": "Replacement cron expression for modify",
						},
						"prompt": map[string]any{
							"type":        "string",
							"description": "Replacement prompt text for modify",
						},
						"cwd": map[string]any{
							"type":        "string",
							"description": "Replacement working directory for modify",
						},
						"purpose": map[string]any{
							"type":        "string",
							"description": "Replacement purpose text for modify",
						},
					},
					"required": []string{"action"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "ash_read_workspace_file",
				Description: "Read a file inside the Ash workspace at $XDG_CONFIG_HOME/ash",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Path relative to $XDG_CONFIG_HOME/ash",
						},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "ash_write_workspace_file",
				Description: "Write a file inside the Ash workspace at $XDG_CONFIG_HOME/ash and update inventory.md",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Path relative to $XDG_CONFIG_HOME/ash",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "File contents to write",
						},
						"purpose": map[string]any{
							"type":        "string",
							"description": "Purpose text stored in $XDG_CONFIG_HOME/ash/inventory.md",
						},
					},
					"required": []string{"path", "content", "purpose"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "read_scratch_file",
				Description: "Read a file in the current session's scratch workspace. Use for existing notes or artifacts; paths are relative to the session scratch root. The result includes an exact absolute_path for run_python3 or commands.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Relative path to the file in this session",
						},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "write_scratch_file",
				Description: "Create or overwrite a file with complete contents in this session's scratch workspace. Use for an initial artifact or full rewrite; the result includes its exact absolute_path.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Relative path to the file in this session",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "File contents to write",
						},
					},
					"required": []string{"path", "content"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "append_scratch_file",
				Description: "Append literal content to a file in this session's scratch workspace, creating it if missing. No newline is added automatically; the result includes its exact absolute_path.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Relative path to the file in this session",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "Content to append",
						},
					},
					"required": []string{"path", "content"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "replace_scratch_file",
				Description: "Replace the complete contents of a file in this session's scratch workspace (creates it if missing). Use edit_scratch_file for one uniquely matching fragment; result includes exact absolute_path.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path":    map[string]any{"type": "string", "description": "Relative path to the file in this session"},
						"content": map[string]any{"type": "string", "description": "Complete replacement contents"},
					},
					"required": []string{"path", "content"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "edit_scratch_file",
				Description: "Replace one uniquely matching literal text fragment in an existing session scratch file. Fails without changing the file if the old text is missing or ambiguous; use replace_scratch_file for a complete rewrite.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path":     map[string]any{"type": "string", "description": "Relative path to the file in this session"},
						"old_text": map[string]any{"type": "string", "description": "Non-empty literal text that must occur exactly once"},
						"new_text": map[string]any{"type": "string", "description": "Replacement text; may be empty to delete the match"},
					},
					"required": []string{"path", "old_text", "new_text"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "read_conversation_history",
				Description: "Read persisted prior messages for this session. Use this for turns older than the automatically included most recent turn, or for more details not present there. By default returns the last 5 prompts; use keyword for a case-insensitive search of all persisted messages. Returns at most 20 messages.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"last_n_prompts": map[string]any{"type": "integer", "minimum": 0, "description": "Number of recent user prompts to include; defaults to 5"},
						"keyword":        map[string]any{"type": "string", "description": "Case-insensitive substring search over persisted messages; when combined with last_n_prompts, filters within that window"},
						"offset":         map[string]any{"type": "integer", "minimum": 0, "description": "Zero-based offset into the selected messages; defaults to 0"},
						"limit":          map[string]any{"type": "integer", "minimum": 1, "maximum": historyToolMaxReturned, "description": "Maximum messages to return (at most 20); defaults to the remaining selected messages"},
					},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "list_scratch_files",
				Description: "List files in this session's scratch workspace to rediscover existing artifacts. Returns sorted relative and absolute paths, byte sizes, and a continuation offset; excludes hidden files and symlinks.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"offset": map[string]any{"type": "integer", "minimum": 0, "description": "Zero-based offset; defaults to 0"},
						"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "Page size from 1 to 100; defaults to 100"},
					},
				},
			},
		},
	}
	if pythonExecutionAvailable() {
		tools = append(tools, toolDefinition{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "run_python3",
				Description: "Execute either non-empty Python code or one .py script in the current session's managed scratch directory. Provide exactly one of code or script_path; script_path must be the absolute_path returned by write_scratch_file. This is the only supported way to run Python; python3 is not directly allowlisted for run_unix_command/run_unix_pipeline.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"code": map[string]any{
							"type":        "string",
							"description": "Python source to execute with python3 -c",
						},
						"script_path": map[string]any{
							"type":        "string",
							"description": "Absolute path returned by write_scratch_file for a .py script",
						},
						"argv": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "string",
							},
							"description": "Direct arguments passed to the selected code or script",
						},
						"stdin": map[string]any{
							"type":        "string",
							"description": "Optional text delivered to the process's standard input, avoiding a separate scratch file for input data",
						},
					},
				},
			},
		})
	}
	if !isChildAgent() {
		tools = append(tools, toolDefinition{
			Type: "function",
			Function: toolFunctionDefinition{
				Name:        "run_sub_agent",
				Description: "Delegate one focused, independent task to a child ash agent. The child has the same working directory, configuration, tools, and OS permissions, returns a bounded result, and cannot delegate again. Use only when the task is worth the delegation overhead; do not include the parent conversation or secrets in the prompt.",
				Parameters: map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties": map[string]any{
						"prompt": map[string]any{
							"type":        "string",
							"minLength":   1,
							"maxLength":   maxAgentPromptBytes,
							"description": "Concise objective with only essential constraints, relevant paths, and expected compact result.",
						},
					},
					"required": []string{"prompt"},
				},
			},
		})
	}
	return tools
}

// CallTool dispatches a tool call to the matching local shim handler and returns the serialized result.
func (s localToolShim) CallTool(ctx context.Context, name string, args map[string]any) string {
	var result toolCommandResult

	switch name {
	case "run_sub_agent":
		result = s.callSubAgent(ctx, args)
	case "run_unix_command":
		result = s.callUnixCommand(ctx, args)
	case "run_unix_pipeline":
		result = s.callUnixPipeline(ctx, args)
	case "run_python3", "python3":
		result = s.callPython3(ctx, args)
	case "schedule_future_prompt":
		result = s.callScheduleFuturePrompt(ctx, args)
	case "schedule_recurring_prompt":
		result = s.callScheduleRecurringPrompt(ctx, args)
	case "manage_recurring_jobs":
		result = s.callManageRecurringJobs(ctx, args)
	case "ash_read_workspace_file":
		result = s.callReadWorkspaceFile(args)
	case "ash_write_workspace_file":
		result = s.callWriteWorkspaceFile(args)
	case "read_scratch_file":
		result = s.callReadScratchFile(args)
	case "write_scratch_file":
		result = s.callWriteScratchFile(ctx, args)
	case "append_scratch_file":
		result = s.callAppendScratchFile(ctx, args)
	case "replace_scratch_file":
		result = s.callReplaceScratchFile(ctx, args)
	case "edit_scratch_file":
		result = s.callEditScratchFile(ctx, args)
	case "list_scratch_files":
		result = s.callListScratchFiles(args)
	case "read_conversation_history":
		result = s.callReadConversationHistory(args)
	default:
		result = toolCommandResult{OK: false, Error: fmt.Sprintf("unknown tool: %s", name), EID: "Ryr9hU7l"}
	}
	result.Untrusted = true
	decorateToolCommandResult(&result)

	encoded, err := json.Marshal(result)
	if err != nil {
		return fmt.Sprintf(`{"ok":false,"error":"failed to encode tool result: %s"}`, sanitizeJSONError(err.Error()))
	}

	return string(encoded)
}

func (s localToolShim) callSubAgent(ctx context.Context, args map[string]any) toolCommandResult {
	if isChildAgent() {
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: "child agents cannot create sub-agents", EID: "J9QJ8y8p"}
	}
	prompt, ok := toStringArg(args["prompt"])
	if !ok || strings.TrimSpace(prompt) == "" {
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: "prompt must be a non-empty string", EID: "J9QJ8y8p"}
	}
	if !utf8.ValidString(prompt) {
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: "prompt must be valid UTF-8", EID: "J9QJ8y8p"}
	}
	if len(prompt) > maxAgentPromptBytes {
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: fmt.Sprintf("prompt exceeds %d bytes", maxAgentPromptBytes), EID: "J9QJ8y8p"}
	}
	for key := range args {
		if key != "prompt" {
			return toolCommandResult{OK: false, Command: "run_sub_agent", Error: "unsupported sub-agent argument", EID: "J9QJ8y8p"}
		}
	}
	if s.agents == nil || !s.agents.reserve() {
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: "maximum sub-agent count reached", EID: "J9QJ8y8p"}
	}

	parentID, err := sanitizedSessionIDForLogFile()
	if err != nil {
		s.agents.release()
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: err.Error(), EID: "J9QJ8y8p"}
	}
	childID, err := generateChildSessionID(parentID)
	if err != nil {
		s.agents.release()
		return toolCommandResult{OK: false, Command: "run_sub_agent", Error: err.Error(), EID: "J9QJ8y8p"}
	}
	started := time.Now()
	result := runSubAgentCommand(ctx, prompt, childID)
	slog.Debug("sub-agent completed", "request_id", requestIDFromContext(ctx), "parent_session_id", parentID, "child_session_id", childID, "ok", result.OK, "exit_code", result.ExitCode, "stdout_bytes", len(result.Stdout), "stderr_bytes", len(result.Stderr), "EID", "QeR8y5aL")
	if metrics := executionMetricsFromContext(ctx); metrics != nil {
		metrics.addSubAgent(time.Since(started), result)
	}
	return result
}

func rejectedValue(value string) string {
	const maxBytes = 128
	var result strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) {
			continue
		}
		if result.Len()+utf8.RuneLen(r) > maxBytes {
			return result.String() + "..."
		}
		result.WriteRune(r)
	}
	return result.String()
}

// callUnixPipeline executes a validated pipeline without invoking a shell.
func (s localToolShim) callUnixPipeline(ctx context.Context, args map[string]any) toolCommandResult {
	if isChildAgent() && pipelineContainsAsh(args) {
		return toolCommandResult{OK: false, Command: "run_unix_pipeline", Error: "child agents cannot invoke ash", EID: "J9QJ8y8p"}
	}
	pipeline, ok := toStringArg(args["pipeline"])
	if !ok {
		return toolCommandResult{OK: false, Error: "pipeline must be a string", EID: "jGDQaWr5"}
	}

	parts := strings.Split(pipeline, "|")
	if len(parts) < 2 || len(parts) > 16 {
		return toolCommandResult{OK: false, Command: pipeline, Error: "pipeline must contain between 2 and 16 commands separated by |", EID: "8Q8QmB9t"}
	}

	commands := make([][]string, 0, len(parts))
	for _, part := range parts {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			return toolCommandResult{OK: false, Command: pipeline, Error: "pipeline commands must not be empty", EID: "o3UdEAP7"}
		}
		commandName := normalizeToolName(fields[0])
		if commandName == "" {
			return toolCommandResult{OK: false, Command: pipeline, Error: "pipeline command must be a bare executable name", EID: "o3UdEAP7"}
		}
		if _, allowed := s.allowlist[commandName]; !allowed {
			return toolCommandResult{OK: false, Command: commandName, Error: fmt.Sprintf("command is not allowlisted: %q", rejectedValue(commandName)), EID: "ABLaPipP"}
		}
		for _, arg := range fields[1:] {
			if isBlockedArgument(arg) {
				return toolCommandResult{OK: false, Command: pipeline, Error: fmt.Sprintf("argument contains blocked shell control pattern: %q", rejectedValue(arg)), EID: "nnbIek1C"}
			}
			if isBlockedDotfileArgument(arg) {
				return toolCommandResult{OK: false, Command: pipeline, Error: fmt.Sprintf("argument references a hidden dotfile: %q", rejectedValue(arg)), EID: "Dz9QaLm2"}
			}
		}
		invocation, isManagedPython := managedPythonInvocation(commandName, fields[1:])
		if isManagedPython {
			if !pythonExecutionAvailable() {
				return toolCommandResult{OK: false, Command: commandName, Error: "Python execution is not available", EID: "sLf6Wk8P"}
			}
			commands = append(commands, invocation)
		} else {
			commands = append(commands, fields)
		}
	}

	return toolPipelineRunner(ctx, commands, pipeline, toolTimeout(), toolOutputLimit())
}

// callUnixCommand executes an allowlisted Unix command with the provided arguments and validates safety constraints.
func (s localToolShim) callUnixCommand(ctx context.Context, args map[string]any) toolCommandResult {
	commandInput, ok := toStringArg(args["command"])
	if !ok {
		return toolCommandResult{OK: false, Error: "command must be a string", EID: "jGDQaWr5"}
	}

	fields := strings.Fields(commandInput)
	if len(fields) == 0 {
		return toolCommandResult{OK: false, Error: "command must be a bare executable name", EID: "8Q8QmB9t"}
	}

	commandName := fields[0]
	inlineArgs := fields[1:]

	commandName = normalizeToolName(commandName)
	if commandName == "" {
		return toolCommandResult{OK: false, Error: "command must be a bare executable name", EID: "o3UdEAP7"}
	}
	if isChildAgent() && isAshExecutableName(commandName) {
		return toolCommandResult{OK: false, Command: commandName, Error: "child agents cannot invoke ash", EID: "J9QJ8y8p"}
	}

	if _, allowed := s.allowlist[commandName]; !allowed {
		return toolCommandResult{OK: false, Command: commandName, Error: fmt.Sprintf("command is not allowlisted: %q", rejectedValue(commandName)), EID: "ABLaPipP"}
	}

	argv, err := toCommandArgSlice(args["args"])
	if err != nil {
		return toolCommandResult{OK: false, Command: commandName, Error: err.Error(), EID: "8t4jO24H"}
	}
	argv = append(inlineArgs, argv...)

	for _, arg := range argv {
		if isBlockedArgument(arg) {
			return toolCommandResult{OK: false, Command: commandName, Error: fmt.Sprintf("argument contains blocked shell control pattern: %q", rejectedValue(arg)), EID: "nnbIek1C"}
		}
		if isBlockedDotfileArgument(arg) {
			return toolCommandResult{OK: false, Command: commandName, Error: fmt.Sprintf("argument references a hidden dotfile: %q", rejectedValue(arg)), EID: "Vx3TfRk8"}
		}
	}

	recordScratchExecArgs(ctx, argv)

	// Bundled .py tools run under the managed interpreter so third-party deps resolve.
	if invocation, ok := managedPythonInvocation(commandName, argv); ok {
		if !pythonExecutionAvailable() {
			return toolCommandResult{OK: false, Command: commandName, Error: "Python execution is not available", EID: "sLf6Wk8P"}
		}
		return toolCommandRunner(ctx, invocation[0], invocation[1:], toolTimeout(), toolOutputLimit())
	}

	// Native binary plugins run directly from the user or system plugin directory.
	if pluginPath, ok := managedNativePlugin(commandName); ok {
		return toolCommandRunner(ctx, pluginPath, argv, toolTimeout(), toolOutputLimit())
	}

	return toolCommandRunner(ctx, commandName, argv, toolTimeout(), toolOutputLimit())
}

// recordScratchExecArgs records an execution metric for every argv entry that resolves inside
// the current session's scratch directory (e.g. a script path passed to an interpreter).
func recordScratchExecArgs(ctx context.Context, argv []string) {
	metrics := executionMetricsFromContext(ctx)
	if metrics == nil {
		return
	}
	scratchRoot, err := ashScratchSessionRoot()
	if err != nil {
		return
	}
	for _, arg := range argv {
		if rel, ok := scratchRelativePathIfWithin(scratchRoot, arg); ok {
			metrics.addScratchExec(rel)
		}
	}
}

// callPython3 executes inline Python code or one Python script from the current scratch session.
func (s localToolShim) callPython3(ctx context.Context, args map[string]any) toolCommandResult {
	if !pythonExecutionAvailable() {
		return toolCommandResult{OK: false, Command: "python3", Error: "Python execution is not available", EID: "sLf6Wk8P"}
	}

	code, hasCode := toStringArg(args["code"])
	scriptPath, hasScriptPath := toStringArg(args["script_path"])
	if hasCode && strings.TrimSpace(code) == "" {
		return toolCommandResult{OK: false, Command: "python3", Error: "code must be a non-empty string", EID: "GmnCP0Ho"}
	}
	if hasScriptPath && strings.TrimSpace(scriptPath) == "" {
		return toolCommandResult{OK: false, Command: "python3", Error: "script_path must be a non-empty string", EID: "bF8tK3qL"}
	}
	if hasCode == hasScriptPath {
		return toolCommandResult{OK: false, Command: "python3", Error: "provide exactly one of code or script_path", EID: "kR4mV9xC"}
	}

	argv, err := toStringSliceArg(args["argv"])
	if err != nil {
		return toolCommandResult{OK: false, Command: "python3", Error: err.Error(), EID: "c6BJjKpr"}
	}

	stdin, hasStdin := toStringArg(args["stdin"])
	if hasStdin && !utf8.ValidString(stdin) {
		return toolCommandResult{OK: false, Command: "python3", Error: "stdin must be valid UTF-8", EID: "n4wQzB7x"}
	}

	for _, arg := range argv {
		if isBlockedArgument(arg) {
			return toolCommandResult{OK: false, Command: "python3", Error: "argv contains blocked shell control pattern", EID: "WT86KNdu"}
		}
		if isBlockedDotfileArgument(arg) {
			return toolCommandResult{OK: false, Command: "python3", Error: "argv references a hidden dotfile", EID: "Ns7CjBp4"}
		}
	}

	var pythonArgs []string
	if hasCode {
		pythonArgs = append([]string{"-c", code}, argv...)
	} else {
		root, rootErr := ashScratchSessionRoot()
		if rootErr != nil {
			return toolCommandResult{OK: false, Command: "python3", Error: rootErr.Error(), EID: "wC7pL2nR"}
		}
		absolutePath, _, pathErr := resolveScratchPath(root, scriptPath)
		if pathErr != nil {
			return toolCommandResult{OK: false, Command: "python3", Error: pathErr.Error(), EID: "zV5hQ1dN"}
		}
		if !strings.HasSuffix(absolutePath, ".py") {
			return toolCommandResult{OK: false, Command: "python3", Error: "script_path must name a .py file", EID: "pM9xJ6sB"}
		}
		info, statErr := os.Stat(absolutePath)
		if statErr != nil {
			return toolCommandResult{OK: false, Command: "python3", Error: statErr.Error(), EID: "dQ3fH8vT"}
		}
		if info.IsDir() {
			return toolCommandResult{OK: false, Command: "python3", Error: "script_path must name a regular file", EID: "gN4kW7cS"}
		}
		recordScratchExecArgs(ctx, []string{absolutePath})
		pythonArgs = append([]string{absolutePath}, argv...)
	}
	if hasStdin && stdin != "" {
		return toolCommandWithInputRunner(ctx, ashPythonInterpreter(), pythonArgs, stdin, toolTimeout(), toolOutputLimit())
	}
	return toolCommandRunner(ctx, ashPythonInterpreter(), pythonArgs, toolTimeout(), toolOutputLimit())
}

// callScheduleFuturePrompt schedules a future ash prompt using launchd and returns the resulting execution status.
func (s localToolShim) callScheduleFuturePrompt(ctx context.Context, args map[string]any) toolCommandResult {
	if isChildAgent() {
		return toolCommandResult{OK: false, Command: "launchctl", Error: "child agents cannot schedule ash invocations", EID: "J9QJ8y8p"}
	}
	prompt, ok := toStringArg(args["prompt"])
	if !ok || strings.TrimSpace(prompt) == "" {
		return toolCommandResult{OK: false, Command: "launchctl", Error: "prompt must be a non-empty string", EID: "PLVMuQid"}
	}
	when, ok := toStringArg(args["when"])
	if !ok || strings.TrimSpace(when) == "" {
		return toolCommandResult{OK: false, Command: "launchctl", Error: "when must be a non-empty string", EID: "qMF65jqp"}
	}
	scheduledAt, err := parseFutureScheduleTime(when, timeNow())
	if err != nil {
		return toolCommandResult{OK: false, Command: "launchctl", Error: err.Error(), EID: "BYsHkqp5"}
	}

	cwd, err := optionalStringArg(args, "cwd")
	if err != nil {
		return toolCommandResult{OK: false, Command: "launchctl", Error: err.Error(), EID: "3qd8ULhl"}
	}

	label, plistPath, plistContent, err := buildFuturePromptLaunchAgent(prompt, cwd, scheduledAt)
	if err != nil {
		return toolCommandResult{OK: false, Command: "launchctl", Error: err.Error(), EID: "ldXnrVSd"}
	}
	if err := osMkdirAll(filepath.Dir(plistPath), 0o700); err != nil {
		return toolCommandResult{OK: false, Command: "launchctl", Error: err.Error(), EID: "h8wUphkW"}
	}
	if err := osWriteFile(plistPath, []byte(plistContent), 0o600); err != nil {
		return toolCommandResult{OK: false, Command: "launchctl", Error: err.Error(), EID: "IN04IUqF"}
	}

	serviceDomain := fmt.Sprintf("gui/%d", os.Getuid())
	result := toolCommandRunner(ctx, "launchctl", []string{"bootstrap", serviceDomain, plistPath}, defaultLaunchdTimeout, toolOutputLimit())
	if !result.OK {
		return result
	}

	result.Stdout = fmt.Sprintf("scheduled future job label=%s at=%s plist=%s", label, scheduledAt.Format(time.RFC3339), plistPath)
	return result
}

// callScheduleRecurringPrompt creates a recurring crontab entry that re-invokes ash on the supplied schedule.
func (s localToolShim) callScheduleRecurringPrompt(ctx context.Context, args map[string]any) toolCommandResult {
	if isChildAgent() {
		return toolCommandResult{OK: false, Command: "crontab", Error: "child agents cannot schedule ash invocations", EID: "J9QJ8y8p"}
	}
	prompt, ok := toStringArg(args["prompt"])
	if !ok || strings.TrimSpace(prompt) == "" {
		return toolCommandResult{OK: false, Command: "crontab", Error: "prompt must be a non-empty string", EID: "isM7Rvej"}
	}

	cronExpr, ok := toStringArg(args["cron"])
	if !ok {
		return toolCommandResult{OK: false, Command: "crontab", Error: "cron must be a string", EID: "DFyb7D5R"}
	}
	cronExpr = strings.TrimSpace(cronExpr)
	if err := validateCronExpr(cronExpr); err != nil {
		return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "KYq9yJfj"}
	}

	cwd, err := optionalStringArg(args, "cwd")
	if err != nil {
		return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "Sb3GpJXW"}
	}
	purpose, err := optionalStringArg(args, "purpose")
	if err != nil {
		return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "Aj2YDiWD"}
	}

	meta, line, err := buildRecurringJobLine(prompt, cronExpr, cwd, purpose, "")
	if err != nil {
		return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "x2NlkF1G"}
	}

	content, err := loadCurrentCrontab(ctx)
	if err != nil {
		return toolCommandResult{OK: false, Command: "crontab -l", Error: err.Error(), EID: "qCyMVGqt"}
	}
	updated := appendCrontabLine(content, line)
	writeResult := writeCrontab(ctx, updated)
	if !writeResult.OK {
		return writeResult
	}
	writeResult.Stdout = strings.TrimSpace(fmt.Sprintf("scheduled recurring job id=%s cron=%s", meta.ID, meta.Cron))
	return writeResult
}

// callManageRecurringJobs lists, explains, cancels, or modifies recurring ash jobs stored in the user's crontab.
func (s localToolShim) callManageRecurringJobs(ctx context.Context, args map[string]any) toolCommandResult {
	if isChildAgent() {
		return toolCommandResult{OK: false, Command: "crontab", Error: "child agents cannot manage ash invocations", EID: "J9QJ8y8p"}
	}
	actionRaw, ok := toStringArg(args["action"])
	if !ok {
		return toolCommandResult{OK: false, Command: "crontab", Error: "action must be a string", EID: "hFDmBJwy"}
	}
	action := strings.ToLower(strings.TrimSpace(actionRaw))

	content, err := loadCurrentCrontab(ctx)
	if err != nil {
		return toolCommandResult{OK: false, Command: "crontab -l", Error: err.Error(), EID: "KZSvjnlE"}
	}
	records, err := parseRecurringJobs(content)
	if err != nil {
		return toolCommandResult{OK: false, Command: "crontab -l", Error: err.Error(), EID: "kpCdXkJ4"}
	}

	switch action {
	case "list":
		body, _ := json.Marshal(records)
		return toolCommandResult{OK: true, Command: "crontab -l", ExitCode: 0, Stdout: string(body)}
	case "explain":
		id, _ := toStringArg(args["id"])
		id = strings.TrimSpace(id)
		if id == "" {
			var b strings.Builder
			if len(records) == 0 {
				b.WriteString("no recurring ash jobs found")
			} else {
				for _, rec := range records {
					fmt.Fprintf(&b, "id=%s cron=%s cwd=%s purpose=%s\n", rec.Meta.ID, rec.Meta.Cron, rec.Meta.Cwd, strings.TrimSpace(rec.Meta.Purpose))
				}
			}
			return toolCommandResult{OK: true, Command: "crontab -l", ExitCode: 0, Stdout: strings.TrimSpace(b.String())}
		}
		rec, found := findRecurringJob(records, id)
		if !found {
			return toolCommandResult{OK: false, Command: "crontab -l", Error: "recurring job id not found", EID: "vVYTo0QW"}
		}
		return toolCommandResult{
			OK:       true,
			Command:  "crontab -l",
			ExitCode: 0,
			Stdout:   fmt.Sprintf("id=%s cron=%s cwd=%s purpose=%s prompt=%s", rec.Meta.ID, rec.Meta.Cron, rec.Meta.Cwd, strings.TrimSpace(rec.Meta.Purpose), rec.Meta.Prompt),
		}
	case "cancel":
		id, _ := toStringArg(args["id"])
		id = strings.TrimSpace(id)
		if id == "" {
			return toolCommandResult{OK: false, Command: "crontab", Error: "id is required for cancel", EID: "Abfeqr4e"}
		}
		updated, removed := removeRecurringJobFromCrontab(content, id)
		if !removed {
			return toolCommandResult{OK: false, Command: "crontab", Error: "recurring job id not found", EID: "LXmp52fG"}
		}
		result := writeCrontab(ctx, updated)
		if !result.OK {
			return result
		}
		result.Stdout = fmt.Sprintf("canceled recurring job id=%s", id)
		return result
	case "modify":
		id, _ := toStringArg(args["id"])
		id = strings.TrimSpace(id)
		if id == "" {
			return toolCommandResult{OK: false, Command: "crontab", Error: "id is required for modify", EID: "odqZtaW5"}
		}
		rec, found := findRecurringJob(records, id)
		if !found {
			return toolCommandResult{OK: false, Command: "crontab", Error: "recurring job id not found", EID: "QwF0ZRUd"}
		}

		if cronExpr, ok := args["cron"]; ok {
			value, ok := cronExpr.(string)
			if !ok {
				return toolCommandResult{OK: false, Command: "crontab", Error: "cron must be a string", EID: "e3j81cyX"}
			}
			value = strings.TrimSpace(value)
			if err := validateCronExpr(value); err != nil {
				return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "Qzcy0srJ"}
			}
			rec.Meta.Cron = value
		}
		if prompt, ok := args["prompt"]; ok {
			value, ok := prompt.(string)
			if !ok || strings.TrimSpace(value) == "" {
				return toolCommandResult{OK: false, Command: "crontab", Error: "prompt must be a non-empty string", EID: "Zt8MYi2h"}
			}
			rec.Meta.Prompt = strings.TrimSpace(value)
		}
		if cwd, ok := args["cwd"]; ok {
			value, ok := cwd.(string)
			if !ok {
				return toolCommandResult{OK: false, Command: "crontab", Error: "cwd must be a string", EID: "fPDwlvP0"}
			}
			rec.Meta.Cwd = strings.TrimSpace(value)
		}
		if purpose, ok := args["purpose"]; ok {
			value, ok := purpose.(string)
			if !ok {
				return toolCommandResult{OK: false, Command: "crontab", Error: "purpose must be a string", EID: "LYvpumps"}
			}
			rec.Meta.Purpose = strings.TrimSpace(value)
		}

		script, err := buildScheduledInvocationScriptWithEnv(rec.Meta.Prompt, rec.Meta.Cwd, rec.Meta.Env)
		if err != nil {
			return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "yL111oxZ"}
		}
		line, err := buildRecurringCrontabLine(rec.Meta, script)
		if err != nil {
			return toolCommandResult{OK: false, Command: "crontab", Error: err.Error(), EID: "0ebHsoMO"}
		}
		updated := replaceRecurringJobLine(content, id, line)
		result := writeCrontab(ctx, updated)
		if !result.OK {
			return result
		}
		result.Stdout = fmt.Sprintf("modified recurring job id=%s", id)
		return result
	default:
		return toolCommandResult{OK: false, Command: "crontab", Error: "action must be one of list, cancel, modify, explain", EID: "UqRfg64F"}
	}
}

// callReadWorkspaceFile reads a file from the canonical ash workspace and returns its contents with the workspace-relative path.
func (s localToolShim) callReadWorkspaceFile(args map[string]any) toolCommandResult {
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: "ash_read_workspace_file", Error: "path must be a non-empty string", EID: "CG1OcnY1"}
	}
	root, err := ashWorkspaceDir()
	if err != nil {
		return toolCommandResult{OK: false, Command: "ash_read_workspace_file", Error: err.Error(), EID: "vf5wMgIA"}
	}
	absolutePath, relPath, err := resolveWorkspacePath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: "ash_read_workspace_file", Error: err.Error(), EID: "QuI4aNev"}
	}

	content, err := osReadFile(absolutePath)
	if err != nil {
		return toolCommandResult{OK: false, Command: "ash_read_workspace_file", Error: err.Error(), EID: "j2lS5Gcq"}
	}
	payload := string(content)
	if strictSecurityModeEnabled() {
		sanitized, blocked := sanitizeUntrustedTextForModel(payload)
		if blocked {
			sanitized = "[blocked potential prompt-injection content from untrusted source]"
		}
		payload = formatUntrustedEvidenceBlock("file_content", relPath, sanitized)
	}

	return toolCommandResult{OK: true, Command: "ash_read_workspace_file", ExitCode: 0, Stdout: fmt.Sprintf("path=%s\n%s", relPath, payload)}
}

// callWriteWorkspaceFile writes a file into the canonical ash workspace and records its purpose in the workspace inventory.
func (s localToolShim) callWriteWorkspaceFile(args map[string]any) toolCommandResult {
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: "path must be a non-empty string", EID: "bcrwU2oy"}
	}
	content, ok := toStringArg(args["content"])
	if !ok {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: "content must be a string", EID: "5UBAdjJm"}
	}
	purpose, ok := toStringArg(args["purpose"])
	if !ok || strings.TrimSpace(purpose) == "" {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: "purpose must be a non-empty string", EID: "UGCt8jy5"}
	}

	root, err := ashWorkspaceDir()
	if err != nil {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: err.Error(), EID: "DZWzaDfp"}
	}
	if err := osMkdirAll(root, 0o700); err != nil {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: err.Error(), EID: "P4ycQbQa"}
	}
	absolutePath, relPath, err := resolveWorkspacePath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: err.Error(), EID: "2cY8kwX2"}
	}

	if err := osMkdirAll(filepath.Dir(absolutePath), 0o700); err != nil {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: err.Error(), EID: "c8bZZLmn"}
	}
	if err := osWriteFile(absolutePath, []byte(content), 0o600); err != nil {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: err.Error(), EID: "SJBHjzxh"}
	}
	if err := updateWorkspaceInventory(root, relPath, strings.TrimSpace(purpose)); err != nil {
		return toolCommandResult{OK: false, Command: "ash_write_workspace_file", Error: err.Error(), EID: "kUR2qxI1"}
	}

	return toolCommandResult{OK: true, Command: "ash_write_workspace_file", ExitCode: 0, Stdout: fmt.Sprintf("wrote %s", relPath)}
}

func (s localToolShim) callReadScratchFile(args map[string]any) toolCommandResult {
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: "read_scratch_file", Error: "path must be a non-empty string", EID: "uVm1k7c0"}
	}
	root, err := ashScratchSessionRoot()
	if err != nil {
		return toolCommandResult{OK: false, Command: "read_scratch_file", Error: err.Error(), EID: "nZM5YQn7"}
	}
	absolutePath, relPath, err := resolveScratchPath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: "read_scratch_file", Error: err.Error(), EID: "h2XPvVtL"}
	}
	content, err := osReadFile(absolutePath)
	if err != nil {
		return toolCommandResult{OK: false, Command: "read_scratch_file", Error: err.Error(), EID: "yh6bZ1NG"}
	}
	payload := string(content)
	if strictSecurityModeEnabled() {
		sanitized, blocked := sanitizeUntrustedTextForModel(payload)
		if blocked {
			sanitized = "[blocked potential prompt-injection content from untrusted source]"
		}
		payload = formatUntrustedEvidenceBlock("file_content", relPath, sanitized)
	}
	if err := updateScratchAccessMarker(root); err != nil {
		return toolCommandResult{OK: false, Command: "read_scratch_file", Error: err.Error(), EID: "G4rQePRH"}
	}
	return toolCommandResult{OK: true, Command: "read_scratch_file", ExitCode: 0, Stdout: fmt.Sprintf("path=%s\nabsolute_path=%s\n%s", relPath, absolutePath, payload)}
}

func (s localToolShim) callWriteScratchFile(ctx context.Context, args map[string]any) toolCommandResult {
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: "path must be a non-empty string", EID: "Sz2W91zM"}
	}
	content, ok := toStringArg(args["content"])
	if !ok {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: "content must be a string", EID: "ke8gAfiS"}
	}
	root, err := ashScratchSessionRoot()
	if err != nil {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: err.Error(), EID: "fL3MHcQP"}
	}
	absolutePath, relPath, err := resolveScratchPath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: err.Error(), EID: "Q6k2ud7x"}
	}
	if err := osMkdirAll(filepath.Dir(absolutePath), 0o700); err != nil {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: err.Error(), EID: "d6pJYDoL"}
	}
	if err := osWriteFile(absolutePath, []byte(content), 0o600); err != nil {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: err.Error(), EID: "T2f1nJqH"}
	}
	if err := updateScratchAccessMarker(root); err != nil {
		return toolCommandResult{OK: false, Command: "write_scratch_file", Error: err.Error(), EID: "P9U2vU7Q"}
	}
	if metrics := executionMetricsFromContext(ctx); metrics != nil {
		metrics.addScratchWrite(relPath)
	}
	return toolCommandResult{OK: true, Command: "write_scratch_file", ExitCode: 0, Stdout: fmt.Sprintf("wrote %s\nabsolute_path=%s", relPath, absolutePath)}
}

func (s localToolShim) callAppendScratchFile(ctx context.Context, args map[string]any) toolCommandResult {
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: "path must be a non-empty string", EID: "AvW1nY6Q"}
	}
	content, ok := toStringArg(args["content"])
	if !ok {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: "content must be a string", EID: "r2Hk1HeP"}
	}
	root, err := ashScratchSessionRoot()
	if err != nil {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: err.Error(), EID: "HnD2J7oW"}
	}
	absolutePath, relPath, err := resolveScratchPath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: err.Error(), EID: "v1sK2d5J"}
	}
	if err := osMkdirAll(filepath.Dir(absolutePath), 0o700); err != nil {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: err.Error(), EID: "kC2tD5cY"}
	}
	current, err := osReadFile(absolutePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: err.Error(), EID: "bD2M3w4w"}
	}
	if err := osWriteFile(absolutePath, append(current, []byte(content)...), 0o600); err != nil {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: err.Error(), EID: "yM2Se3E9"}
	}
	if err := updateScratchAccessMarker(root); err != nil {
		return toolCommandResult{OK: false, Command: "append_scratch_file", Error: err.Error(), EID: "sR5qCdHV"}
	}
	if metrics := executionMetricsFromContext(ctx); metrics != nil {
		metrics.addScratchWrite(relPath)
	}
	return toolCommandResult{OK: true, Command: "append_scratch_file", ExitCode: 0, Stdout: fmt.Sprintf("appended %s\nabsolute_path=%s", relPath, absolutePath)}
}

func (s localToolShim) callReplaceScratchFile(ctx context.Context, args map[string]any) toolCommandResult {
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: "path must be a non-empty string", EID: "jW1Vw7Xb"}
	}
	content, ok := toStringArg(args["content"])
	if !ok {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: "content must be a string", EID: "eh8Kf1eU"}
	}
	root, err := ashScratchSessionRoot()
	if err != nil {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: err.Error(), EID: "R7w7fY5L"}
	}
	absolutePath, relPath, err := resolveScratchPath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: err.Error(), EID: "v6Qc7T9b"}
	}
	if err := osMkdirAll(filepath.Dir(absolutePath), 0o700); err != nil {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: err.Error(), EID: "tE7Kf1Vv"}
	}
	if err := osWriteFile(absolutePath, []byte(content), 0o600); err != nil {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: err.Error(), EID: "Y3M8prKJ"}
	}
	if err := updateScratchAccessMarker(root); err != nil {
		return toolCommandResult{OK: false, Command: "replace_scratch_file", Error: err.Error(), EID: "gN8F6LqP"}
	}
	if metrics := executionMetricsFromContext(ctx); metrics != nil {
		metrics.addScratchWrite(relPath)
	}
	return toolCommandResult{OK: true, Command: "replace_scratch_file", ExitCode: 0, Stdout: fmt.Sprintf("replaced %s\nabsolute_path=%s", relPath, absolutePath)}
}

func (s localToolShim) callEditScratchFile(ctx context.Context, args map[string]any) toolCommandResult {
	const command = "edit_scratch_file"
	rel, ok := toStringArg(args["path"])
	if !ok || strings.TrimSpace(rel) == "" {
		return toolCommandResult{OK: false, Command: command, Error: "path must be a non-empty string", EID: "2KOWg11m"}
	}
	oldText, ok := toStringArg(args["old_text"])
	if !ok || oldText == "" {
		return toolCommandResult{OK: false, Command: command, Error: "old_text must be a non-empty string", EID: "Jwyv3Xhq"}
	}
	newText, ok := toStringArg(args["new_text"])
	if !ok {
		return toolCommandResult{OK: false, Command: command, Error: "new_text must be a string", EID: "kWd4OGNA"}
	}
	root, err := ashScratchSessionRoot()
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "J1WMGV17"}
	}
	absolutePath, relPath, err := resolveScratchPath(root, rel)
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "ZJRU4hja"}
	}
	content, err := osReadFile(absolutePath)
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "kceD0smC"}
	}
	original := string(content)
	matches := 0
	matchAt := -1
	searchFrom := 0
	for searchFrom <= len(original)-len(oldText) {
		index := strings.Index(original[searchFrom:], oldText)
		if index < 0 {
			break
		}
		matchAt = searchFrom + index
		matches++
		searchFrom = matchAt + 1
	}
	if matches == 0 {
		return toolCommandResult{OK: false, Command: command, Error: "old_text was not found; file was not changed", EID: "3MPnufAG"}
	}
	if matches != 1 {
		return toolCommandResult{OK: false, Command: command, Error: "old_text is ambiguous; file was not changed", EID: "BJgePCG4"}
	}
	updated := original[:matchAt] + newText + original[matchAt+len(oldText):]
	if err := osWriteFile(absolutePath, []byte(updated), 0o600); err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "fVFCoZh3"}
	}
	if err := updateScratchAccessMarker(root); err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "4yix04w3"}
	}
	if metrics := executionMetricsFromContext(ctx); metrics != nil {
		metrics.addScratchWrite(relPath)
	}
	return toolCommandResult{OK: true, Command: command, ExitCode: 0, Stdout: fmt.Sprintf("edited %s\nabsolute_path=%s", relPath, absolutePath)}
}

type scratchFileEntry struct {
	Path      string `json:"path"`
	Absolute  string `json:"absolute_path"`
	SizeBytes int64  `json:"size_bytes"`
}

type scratchFileListing struct {
	Files      []scratchFileEntry `json:"files"`
	Offset     int                `json:"offset"`
	NextOffset *int               `json:"next_offset"`
}

func (s localToolShim) callListScratchFiles(args map[string]any) toolCommandResult {
	const command = "list_scratch_files"
	offset, err := scratchPaginationArg(args, "offset", 0, int(^uint(0)>>1))
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "1fgsU9b1"}
	}
	limit, err := scratchPaginationArg(args, "limit", 100, 100)
	if err != nil || limit < 1 {
		if err == nil {
			err = errors.New("limit must be an integer from 1 to 100")
		}
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "GHYcxYcA"}
	}
	root, err := ashScratchSessionRoot()
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "Kge9OK2Q"}
	}
	info, err := os.Stat(root)
	if errors.Is(err, os.ErrNotExist) {
		payload, _ := json.Marshal(scratchFileListing{Files: []scratchFileEntry{}, Offset: offset})
		return toolCommandResult{OK: true, Command: command, ExitCode: 0, Stdout: string(payload)}
	}
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "q7M4vK2p"}
	}
	if !info.IsDir() {
		return toolCommandResult{OK: false, Command: command, Error: "scratch session path is not a directory", EID: "pXAjTAMd"}
	}
	if err := updateScratchAccessMarker(root); err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "lpkmXQQy"}
	}
	var all []scratchFileEntry
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() {
			return nil
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if !fileInfo.Mode().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		all = append(all, scratchFileEntry{Path: filepath.ToSlash(relative), Absolute: path, SizeBytes: fileInfo.Size()})
		return nil
	})
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "p09jmKSt"}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Path < all[j].Path })
	start := min(offset, len(all))
	pageEnd := min(start+limit, len(all))
	for pageEnd >= start {
		listing := scratchFileListing{Files: all[start:pageEnd], Offset: offset}
		if pageEnd < len(all) {
			next := pageEnd
			listing.NextOffset = &next
		}
		payload, err := json.Marshal(listing)
		if err != nil {
			return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "2zt6yNks"}
		}
		if len(payload) <= toolOutputLimit() {
			return toolCommandResult{OK: true, Command: command, ExitCode: 0, Stdout: string(payload)}
		}
		if pageEnd == start {
			return toolCommandResult{OK: false, Command: command, Error: "one file entry exceeds the configured tool output limit", EID: "h9wB808Q"}
		}
		pageEnd--
	}
	return toolCommandResult{OK: false, Command: command, Error: "unable to encode scratch listing page", EID: "To6081re"}
}

func scratchPaginationArg(args map[string]any, key string, defaultValue, maxValue int) (int, error) {
	value, present := args[key]
	if !present || value == nil {
		return defaultValue, nil
	}
	var parsed int64
	switch number := value.(type) {
	case int:
		parsed = int64(number)
	case int32:
		parsed = int64(number)
	case int64:
		parsed = number
	case float64:
		if math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number >= float64(maxValue)+1 || math.Trunc(number) != number {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
		parsed = int64(number)
	case json.Number:
		var err error
		parsed, err = number.Int64()
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	if parsed < 0 || parsed > int64(maxValue) {
		return 0, fmt.Errorf("%s must be between 0 and %d", key, maxValue)
	}
	return int(parsed), nil
}

// callReadConversationHistory returns a bounded slice of persisted prior
// messages for the current history key. It supports a last-N-prompts window
// (default 5) with an optional case-insensitive keyword search, offset/limit
// paging, and a hard cap of 20 returned messages.
func (s localToolShim) callReadConversationHistory(args map[string]any) toolCommandResult {
	const command = "read_conversation_history"
	if strings.TrimSpace(s.historyKey) == "" {
		return toolCommandResult{OK: false, Command: command, Error: "conversation history is not configured for this session", EID: "7rF5MhPj"}
	}
	_, lastNProvided := args["last_n_prompts"]
	if v, present := args["last_n_prompts"]; present && v == nil {
		lastNProvided = false
	}
	lastN, err := historyIntArg(args, "last_n_prompts", defaultHistoryToolPrompts, historyToolMaxPromptsInput)
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "hN3pQr5s"}
	}
	keyword := ""
	if raw, present := args["keyword"]; present && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return toolCommandResult{OK: false, Command: command, Error: "keyword must be a string", EID: "kW4dYt8m"}
		}
		keyword = strings.TrimSpace(value)
	}
	keywordProvided := keyword != ""
	offset, err := historyIntArg(args, "offset", 0, 1000000)
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "oF6sWd2l"}
	}
	_, limitProvided := args["limit"]
	if v, present := args["limit"]; present && v == nil {
		limitProvided = false
	}
	limit, err := historyIntArg(args, "limit", 0, 1000000)
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "lM9vCb3n"}
	}
	if limitProvided && limit < 1 {
		return toolCommandResult{OK: false, Command: command, Error: "limit must be an integer from 1 to 20", EID: "lM9vCb3n"}
	}
	if limit > historyToolMaxReturned {
		limit = historyToolMaxReturned
	}

	path, err := getHistoryPath()
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "7rF5MhPj"}
	}
	data, err := loadHistory(path)
	if err != nil {
		return toolCommandResult{OK: false, Command: command, Error: err.Error(), EID: "UxY51gAq"}
	}
	conversation := data.Conversations[s.historyKey]
	if len(conversation) == 0 {
		return toolCommandResult{OK: false, Command: command, Error: "no conversation history found for this session", EID: "hN3pQr5s"}
	}

	selected := conversation
	if lastNProvided {
		selected = lastNPromptsSlice(conversation, lastN)
	} else if !keywordProvided {
		selected = lastNPromptsSlice(conversation, defaultHistoryToolPrompts)
	}
	if keywordProvided {
		lower := strings.ToLower(keyword)
		filtered := make([]message, 0, len(selected))
		for _, m := range selected {
			if strings.Contains(strings.ToLower(m.Content), lower) || strings.Contains(strings.ToLower(m.Role), lower) {
				filtered = append(filtered, m)
			}
		}
		selected = filtered
	}
	if offset >= len(selected) {
		selected = nil
	} else if offset > 0 {
		selected = selected[offset:]
	}
	if limitProvided && len(selected) > limit {
		selected = selected[:limit]
	}
	if len(selected) > historyToolMaxReturned {
		selected = selected[:historyToolMaxReturned]
	}
	if len(selected) == 0 {
		return toolCommandResult{OK: true, Command: command, ExitCode: 0, Stdout: "no matching history messages"}
	}
	var b strings.Builder
	for i, m := range selected {
		if i > 0 {
			b.WriteString("\n---\n")
		}
		content := truncateHistoryContent(m.Content)
		fmt.Fprintf(&b, "%s: %s", m.Role, content)
	}
	return toolCommandResult{OK: true, Command: command, ExitCode: 0, Stdout: b.String()}
}

func historyIntArg(args map[string]any, key string, defaultValue, maxValue int) (int, error) {
	value, present := args[key]
	if !present || value == nil {
		return defaultValue, nil
	}
	var parsed int64
	switch number := value.(type) {
	case int:
		parsed = int64(number)
	case int32:
		parsed = int64(number)
	case int64:
		parsed = number
	case float64:
		if math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || math.Trunc(number) != number {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
		parsed = int64(number)
	case json.Number:
		numberParsed, err := number.Int64()
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
		parsed = numberParsed
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	if parsed < 0 || parsed > int64(maxValue) {
		return 0, fmt.Errorf("%s must be between 0 and %d", key, maxValue)
	}
	return int(parsed), nil
}

// lastNPromptsSlice returns the slice of conversation covering the last n user
// prompts (counting from the end). Values beyond the available prompts return
// the whole conversation; zero returns empty.
func lastNPromptsSlice(conversation []message, n int) []message {
	if n <= 0 {
		return nil
	}
	count := 0
	for i := len(conversation) - 1; i >= 0; i-- {
		if conversation[i].Role == "user" {
			count++
			if count == n {
				return conversation[i:]
			}
		}
	}
	return conversation
}

func truncateHistoryContent(value string) string {
	if len(value) <= historyToolTruncateBytes {
		return value
	}
	end := historyToolTruncateBytes
	for end > 0 && !utf8.ValidString(value[:end]) {
		end--
	}
	return value[:end] + "\n...truncated..."
}

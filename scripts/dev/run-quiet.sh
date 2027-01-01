#!/usr/bin/env bash
# Copyright (c) 2026 Jonathan L. Conradt
# SPDX-License-Identifier: MIT

# run-quiet.sh — run a command, echoing its output only when it fails.
#
# Used by the Makefile "quiet" verify path so a green run prints one line per
# step plus a final success marker, while a failing run surfaces the full
# output of just the step that failed. The label and result are printed
# together in a single write after the command finishes, so concurrent steps
# (make -j) do not interleave their status lines.
# Set V=1, VERBOSE=1, or ASH_VERBOSE=1 to stream command output.
# --errors-only captures output regardless of verbosity and omits success lines.
#
# Usage: run-quiet.sh [--errors-only] <label> <command> [args...]
# Exit status is the command's exit status (non-zero on failure).

set -u

errors_only=0
verbose=0
if [[ "$1" == "--errors-only" ]]; then
	errors_only=1
	shift
elif [[ "${V:-0}" == "1" || "${VERBOSE:-0}" == "1" || "${ASH_VERBOSE:-0}" == "1" ]]; then
	verbose=1
fi

label="$1"
shift

run_command() {
	if command -v setsid >/dev/null 2>&1; then
		setsid --wait -- "$@" </dev/null
	else
		"$@" </dev/null
	fi
}

log="$(mktemp "${TMPDIR:-/tmp}/ash-verify-${label//[^A-Za-z0-9_.-]/_}.XXXXXX")"
trap 'rm -f "$log"' EXIT

stopped() {
	printf '==> %s ... STOPPED (SIGTSTP)\n' "$label" >&2
	kill -STOP "$$"
}
trap 'stopped' TSTP

failed_signal() {
	printf '==> %s ... FAILED (signal SIG%s)\n' "$label" "$1" >&2
	exit "$2"
}
trap 'failed_signal HUP 129' HUP
trap 'failed_signal INT 130' INT
trap 'failed_signal QUIT 131' QUIT
trap 'failed_signal TERM 143' TERM
trap 'failed_signal TTIN 149' TTIN
trap 'failed_signal TTOU 149' TTOU

if [[ "$verbose" == "1" ]]; then
	run_command "$@"
	status=$?
else
	run_command "$@" >"$log" 2>&1
	status=$?
fi
if [[ "$status" -eq 0 ]]; then
	if [[ "$errors_only" == "0" ]]; then
		printf '==> %s ... ok\n' "$label"
	fi
	exit 0
fi

signal_name=""
if [[ "$status" -gt 128 ]]; then
	signal_number=$((status - 128))
	signal_name="$(kill -l "$signal_number" 2>/dev/null || true)"
fi
if [[ "$verbose" == "1" ]]; then
	if [[ -n "$signal_name" ]]; then
		printf '==> %s ... FAILED (exit %d, signal SIG%s)\n' "$label" "$status" "$signal_name"
	else
		printf '==> %s ... FAILED (exit %d)\n' "$label" "$status"
	fi
	exit "$status"
fi

output="$(cat "$log")"
if [[ -z "$output" ]]; then
	output="(no output captured)"
fi
if [[ -n "$signal_name" ]]; then
	printf '==> %s ... FAILED (exit %d, signal SIG%s)\n----- %s output -----\n%s\n----- end %s output -----\n' \
		"$label" "$status" "$signal_name" "$label" "$output" "$label"
else
	printf '==> %s ... FAILED (exit %d)\n----- %s output -----\n%s\n----- end %s output -----\n' \
		"$label" "$status" "$label" "$output" "$label"
fi
exit "$status"

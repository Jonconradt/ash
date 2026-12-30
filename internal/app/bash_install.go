// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package app

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

func bashRCPath(home string) string {
	return filepath.Join(home, ".bashrc")
}

func bashWrapperFileName() string {
	return ".ash_bashrc"
}

func bashInstallSourceBlock() string {
	return installSourceBlockFromAsset("ash_bootstrap/rc-source-bash.sh")
}

func bashInstallWrapperContent() string {
	content, err := readEmbeddedBootstrapAsset("ash_bootstrap/.ash_bashrc")
	if err == nil {
		return strings.TrimSpace(string(content))
	}
	return fallbackBashInstallWrapperContent()
}

func fallbackBashInstallWrapperContent() string {
	return strings.TrimSpace(`
` + installStartMarker + `
case "$-" in
	*i*) ;;
	*) return ;;
esac
if [[ "${_ASH_LOCAL_BIN_ON_PATH:-}" != 1 ]]; then
	PATH="$HOME/.local/bin:$PATH"
	export PATH
	_ASH_LOCAL_BIN_ON_PATH=1
fi
_ash_managed_bin="${XDG_DATA_HOME:-$HOME/.local/share}/ash/bin"
if [[ -d "$_ash_managed_bin" && ":$PATH:" != *":$_ash_managed_bin:"* ]]; then
	PATH="$_ash_managed_bin:$PATH"
	export PATH
fi
_ash_config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/ash"
_ash_state_dir="${XDG_STATE_HOME:-$HOME/.local/state}/ash"
[[ -f "$_ash_config_dir/.ash_env" ]] && . "$_ash_config_dir/.ash_env"

_ash_run() {
	sh -c '
		trap '\''if command -v pkcheck >/dev/null 2>&1; then command pkcheck --revoke-temp; fi'\'' EXIT
		trap '\''exit 129'\'' HUP
		trap '\''exit 130'\'' INT
		trap '\''exit 143'\'' TERM
		if command -v sudo >/dev/null 2>&1; then
			command sudo -k || exit $?
		fi
		if command -v pkcheck >/dev/null 2>&1; then
			command pkcheck --revoke-temp || exit $?
		elif command -v run0 >/dev/null 2>&1; then
			exit 1
		fi
		command ash "$@"
	' sh "$@"
}

_ash_prompt_processing_enabled() {
	local snooze_file="$_ash_state_dir/.ash_snooze_until"
	local expires_at now
	if [[ ! -r "$snooze_file" ]]; then
		return 0
	fi
	expires_at="$(<"$snooze_file")"
	if [[ ! "$expires_at" =~ ^[0-9]+$ ]]; then
		return 0
	fi
	now="$(date +%s)"
	(( expires_at <= now ))
}

	if [[ "${_ASH_WRAPS_COMMAND_NOT_FOUND:-}" != 1 ]]; then
		if declare -F command_not_found_handle >/dev/null 2>&1; then
			eval "$(declare -f command_not_found_handle | sed '1s/command_not_found_handle/_ash_original_command_not_found_handle/')"
		fi
		_ASH_WRAPS_COMMAND_NOT_FOUND=1
	fi

	command_not_found_handle() {
	if _ash_prompt_processing_enabled; then
		if ! builtin type -P ash >/dev/null 2>&1; then
			if declare -F _ash_original_command_not_found_handle >/dev/null 2>&1; then
				_ash_original_command_not_found_handle "$@"
				return $?
			fi
			printf '%s: command not found\n' "$1" >&2
			return 127
		fi
		_ash_ensure_broker >/dev/null 2>&1
		[[ -n "${ASH_BROKER_LEASE:-}" ]] && touch "$ASH_BROKER_LEASE"
		_ash_run -- "$@"
		return $?
	fi
	if declare -F _ash_original_command_not_found_handle >/dev/null 2>&1; then
		_ash_original_command_not_found_handle "$@"
		return $?
	fi
	return 127
}

ash() {
	if ! builtin type -P ash >/dev/null 2>&1; then
		printf '%s\n' "ash: command not found" >&2
		return 127
	fi
	if [[ "${1:-}" == "mcp" && "${2:-}" == "add" ]]; then
		_ash_ensure_broker >/dev/null 2>&1
		[[ -n "${ASH_BROKER_LEASE:-}" ]] && touch "$ASH_BROKER_LEASE"
	fi
	_ash_run "$@"
}

_ash_should_route() {
  local cmd="$1"
  shift
  local args=("$@")
  local argc=${#args[@]}
	local cmd_lower
	cmd_lower="$(printf '%s' "$cmd" | tr '[:upper:]' '[:lower:]')"
	local natural_wrapper=0
	case "$cmd_lower" in
		what|which|who|where|at|in|for|write) natural_wrapper=1 ;;
		what|which|who|where|at|in|for|write|say) natural_wrapper=1 ;;
	esac

  [[ $argc -eq 0 ]] && return 1

  local a
  for a in "${args[@]}"; do
    [[ "$a" == -* ]] && return 1
  done

	local has_path_like=0
	for a in "${args[@]}"; do
		if [[ "$a" == */* || "$a" == ./* || "$a" == ../* ]]; then
			has_path_like=1
			break
		fi
	done
	if [[ $has_path_like -eq 1 && ( $natural_wrapper -eq 0 || $argc -eq 1 ) ]]; then
		return 1
	fi

	if [[ "$cmd_lower" == "at" ]]; then
		local first_at
		first_at="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
		first_at="${first_at%%[?!.,:;]}"
		if [[ "$first_at" =~ [0-9:] ]]; then
			return 1
		fi
		case "$first_at" in
			now|today|tomorrow|teatime|midnight|noon)
				return 1
				;;
			am|pm)
				return 1
				;;
		esac
	fi

  if [[ "$cmd" == "Time" || "$cmd" == "test" || "$cmd" == "Test" || "$cmd" == "type" || "$cmd" == "Type" ]]; then
    if [[ $argc -eq 1 && "${args[0]}" =~ ^[A-Za-z0-9_.-]+$ ]]; then
      return 1
    fi
  fi

  local full="$cmd"
  for a in "${args[@]}"; do
    full+=" $a"
  done

  [[ "$full" == *\? && $argc -ge 2 ]] && return 0

  local first
  first="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
  case "$first" in
	    is|are|am|do|does|did|can|could|should|would|will|shall|may|might|must|ought|why|how|when|where|who|whom|whose)
			if [[ $argc -ge 2 ]]; then
				if [[ $has_path_like -eq 0 || ( $natural_wrapper -eq 1 && $argc -ge 3 ) ]]; then
					return 0
				fi
			fi
      ;;
  esac

	case "$cmd_lower" in
		write)
			if [[ $argc -ge 2 ]]; then
				local first_token
				first_token="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
				first_token="${first_token%%[?!.,:;]}"
				case "$first_token" in
					a|an|the|this|that|these|those|my|our|your|please|poem)
						return 0
						;;
				 esac
			fi
			;;
		what|which|who|where)
			if [[ $argc -ge 3 ]]; then
				local limit=4
				(( argc < limit )) && limit=$argc
				local i token raw
				for (( i=1; i<limit; i++ )); do
					raw="${args[$i]}"
					token="$(printf '%s' "$raw" | tr '[:upper:]' '[:lower:]')"
					token="${token%%[?!.,:;]}"
					case "$token" in
						is|are|am|do|does|did|can|could|should|would|will|why|how|when|where|who|if)
							return 0
							;;
					esac
				done
			fi
			;;
		say)
			if [[ $argc -ge 2 ]]; then
				local first_token
				first_token="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
				first_token="${first_token%%[?!.,:;]}"
				case "$first_token" in
					out|something|a|an|the|please|why|how|when|where|who|what|can|could|should|would)
						return 0
						;;
				esac
			fi
			;;
		in|for)
			if [[ $argc -ge 2 ]]; then
				local first_token
				first_token="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
				first_token="${first_token%%[?!.,:;]}"
				case "$first_token" in
					this|that|these|those|the|a|an|my|our|your|please|what|when|how|why|who|where|whom|whose|is|are|do|can|could|should|would|will|shall|may|might|must|ought)
						return 0
						;;
				esac
			fi
			;;
		at)
			if [[ $argc -ge 2 ]]; then
				local first_token
				first_token="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
				first_token="${first_token%%[?!.,:;]}"
				case "$first_token" in
					remind|tell|ask|message|note|please|what|when|how|why|who|where)
						return 0
						;;
				esac
			fi
			;;
	esac

  return 1
}

_ash_route_or_delegate() {
  local cmd="$1"
  shift
	if ! _ash_prompt_processing_enabled; then
		command "$cmd" "$@"
		return $?
	fi
  if _ash_should_route "$cmd" "$@"; then
    ash "$cmd" "$@"
    return $?
  fi
  command "$cmd" "$@"
}

_ash_route_or_delegate_builtin() {
  local builtin_name="$1"
  shift
	if ! _ash_prompt_processing_enabled; then
		builtin "$builtin_name" "$@"
		return $?
	fi
  if _ash_should_route "$builtin_name" "$@"; then
    ash "$builtin_name" "$@"
    return $?
  fi
  builtin "$builtin_name" "$@"
}

_ash_route_or_delegate_say() {
  local cmd="$1"
  shift
	if ! _ash_prompt_processing_enabled; then
		command "$cmd" "$@"
		return $?
	fi
  if _ash_should_route "$cmd" "$@"; then
		if command -v say >/dev/null 2>&1; then
			ash --say "$cmd" "$@"
			return $?
		fi
		ash "$cmd" "$@"
		return $?
	fi
  command "$cmd" "$@"
}

what()  { _ash_route_or_delegate what  "$@"; }
What()  { _ash_route_or_delegate What  "$@"; }
write() { _ash_route_or_delegate write "$@"; }
Write() { _ash_route_or_delegate Write "$@"; }
which() { _ash_route_or_delegate which "$@"; }
Which() { _ash_route_or_delegate Which "$@"; }
who()   { _ash_route_or_delegate who   "$@"; }
Who()   { _ash_route_or_delegate Who   "$@"; }
say()   { _ash_route_or_delegate_say say   "$@"; }
Say()   { _ash_route_or_delegate_say Say   "$@"; }
at()    { _ash_route_or_delegate at    "$@"; }
At()    { _ash_route_or_delegate At    "$@"; }
In()    { _ash_route_or_delegate In    "$@"; }
For()   { _ash_route_or_delegate For   "$@"; }

test()  { _ash_route_or_delegate_builtin test "$@"; }
Test()  { _ash_route_or_delegate_builtin test "$@"; }
type()  { _ash_route_or_delegate_builtin type "$@"; }
Type()  { _ash_route_or_delegate_builtin type "$@"; }
Time()  { _ash_route_or_delegate Time "$@"; }
` + installEndMarker)
}

func ensureBashProfileSourcingForInstall(dryRun bool, stdout io.Writer) error {
	home, err := osUserHomeDir()
	if err != nil {
		return err
	}
	profilePath := filepath.Join(home, ".bash_profile")
	line := `[ -f "$HOME/.bashrc" ] && . "$HOME/.bashrc"`

	existing, err := readFileIfExists(profilePath)
	if err != nil {
		return err
	}
	updated := normalizeBashProfileForInstall(existing, line)
	if updated == existing {
		return nil
	}

	if dryRun {
		_, _ = fmt.Fprintf(stdout, "[dry-run] would append ash source line to %s\n", profilePath)
		return nil
	}
	return osWriteFile(profilePath, []byte(updated), 0o600)
}
func normalizeBashProfileForInstall(content, bashRCLine string) string {
	for line := range strings.SplitSeq(content, "\n") {
		if isBashRCSourceLine(strings.TrimSpace(line)) {
			return content
		}
	}

	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + bashRCLine + "\n"
}

func isBashRCSourceLine(line string) bool {
	patterns := []string{
		`[ -f "$HOME/.bashrc" ] && . "$HOME/.bashrc"`,
		`[ -f ~/.bashrc ] && . ~/.bashrc`,
		`[ -f "$HOME/.bashrc" ] && source "$HOME/.bashrc"`,
		`[ -f ~/.bashrc ] && source ~/.bashrc`,
		`. "$HOME/.bashrc"`,
		`. ~/.bashrc`,
		`source "$HOME/.bashrc"`,
		`source ~/.bashrc`,
	}
	return slices.Contains(patterns, line)
}

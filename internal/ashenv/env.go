// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

// Package ashenv handles the managed shell environment files shared by ash and its terminal.
package ashenv

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	FileName     = ".ash_env"
	FishFileName = ".ash_fish_env.fish"
	ProviderKey  = "ASH_AI_PROVIDER"
	EndpointKey  = "ASH_AI_ENDPOINT"
	ModelKey     = "ASH_AI_MODEL"

	preamble = "# managed by ash install\n" +
		"if [ -z \"${ASH_SESSION_ID:-}\" ]; then\n" +
		"\texport ASH_SESSION_ID=\"$(head -c 100 /dev/urandom | LC_ALL=C tr -dc 'a-zA-Z0-9' | fold -w 16 | head -n 1)\"\n" +
		"fi\n"
)

// Render creates the environment file written by ash install.
func Render(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(preamble)
	for _, key := range keys {
		fmt.Fprintf(&b, "export %s=%s\n", key, Quote(values[key]))
	}
	return b.String()
}

// Quote returns a literal Bash or Zsh shell word containing value.
func Quote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func splitExport(line string) (key, raw string, ok bool) {
	body, ok := strings.CutPrefix(strings.TrimSpace(line), "export ")
	if !ok {
		return "", "", false
	}
	key, raw, ok = strings.Cut(body, "=")
	key = strings.TrimSpace(key)
	return key, strings.TrimSpace(raw), ok && key != ""
}

// ParseExport reads the export format used by the installer and updater.
func ParseExport(line string) (key, value string, ok bool) {
	key, raw, ok := splitExport(line)
	if !ok {
		return "", "", false
	}
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return key, strings.ReplaceAll(raw[1:len(raw)-1], `'\''`, "'"), true
	}
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		value, err := strconv.Unquote(raw)
		return key, value, err == nil
	}
	return key, raw, true
}

// RenderFish converts the managed environment to the companion file used by Fish.
func RenderFish(content string) []byte {
	var b strings.Builder
	b.WriteString("# managed by ash install\n")
	b.WriteString("if not set -q ASH_SESSION_ID\n")
	b.WriteString("\tset -gx ASH_SESSION_ID (command head -c 100 /dev/urandom | command tr -dc 'a-zA-Z0-9' | command fold -w 16 | command head -n 1)\n")
	b.WriteString("end\n")
	for line := range strings.SplitSeq(content, "\n") {
		key, value, ok := ParseExport(line)
		if !ok || !strings.HasPrefix(key, "ASH_AI_") {
			continue
		}
		escaped := strings.ReplaceAll(strings.ReplaceAll(value, "\\", "\\\\"), "'", "\\'")
		fmt.Fprintf(&b, "set -gx %s '%s'\n", key, escaped)
	}
	return []byte(b.String())
}

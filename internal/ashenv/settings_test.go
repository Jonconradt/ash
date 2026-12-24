// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package ashenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveAIPreservesCredentialsAndUpdatesShells(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileName)
	const extra = "# User settings\nexport ASH_AI_AUTH_TOKEN='fixture-token'\nexport ASH_MAX_TOOL_ITERS=16\n"
	if err := os.WriteFile(path, []byte(Render(map[string]string{
		ProviderKey: "ollama",
		ModelKey:    "old-model",
	})+extra), 0o600); err != nil {
		t.Fatal(err)
	}
	want := AISettings{Endpoint: "https://example.test/v1", Model: "user's-model"}
	if err := SaveAI(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadAI(root)
	if err != nil || got != want {
		t.Fatalf("LoadAI() = %+v, %v; want %+v", got, err, want)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), extra) || strings.Contains(string(content), ProviderKey+"=") {
		t.Fatal("the credential or unrelated settings changed, or the cleared provider override remained")
	}
	fishPath := filepath.Join(root, FishFileName)
	fish, err := os.ReadFile(fishPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`set -gx ASH_AI_MODEL 'user\'s-model'`,
		"set -gx ASH_AI_ENDPOINT 'https://example.test/v1'",
		"set -gx ASH_AI_AUTH_TOKEN 'fixture-token'",
	} {
		if !strings.Contains(string(fish), line+"\n") {
			t.Errorf("Fish environment is missing %q", line)
		}
	}
	for _, path := range []string{path, fishPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("%s mode = %o, want 0600", info.Name(), got)
		}
	}
}

func TestSaveAILeavesCustomScriptUntouched(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileName)
	const custom = "export ASH_AI_AUTH_TOKEN=\"$(get-token)\"\n"
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveAI(root, AISettings{Model: "new-model"}); err == nil {
		t.Fatal("SaveAI accepted an environment file containing a custom shell command")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != custom {
		t.Fatal("SaveAI altered the custom environment file")
	}
}

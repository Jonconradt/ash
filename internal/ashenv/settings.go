// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package ashenv

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Jonconradt/ash/internal/workspace"
)

// AISettings is the subset of the managed environment editable by the terminal.
type AISettings struct {
	Provider string
	Endpoint string
	Model    string
}

// LoadAI reads the editable settings without sourcing the environment file.
func LoadAI(root string) (AISettings, error) {
	content, err := readEnvironment(root)
	if err != nil {
		return AISettings{}, err
	}
	var cfg AISettings
	lines, _, err := editableLines(content)
	if err != nil {
		return AISettings{}, err
	}
	for _, line := range lines {
		key, value, ok := ParseExport(line)
		if !ok {
			continue
		}
		switch key {
		case ProviderKey:
			cfg.Provider = value
		case EndpointKey:
			cfg.Endpoint = value
		case ModelKey:
			cfg.Model = value
		}
	}
	return cfg, nil
}

// SaveAI updates only the editable exports, leaving credentials and other settings intact.
func SaveAI(root string, cfg AISettings) error {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case "", "ollama", "openai", "google", "gemini", "anthropic", "cohere", "bedrock":
	default:
		return errors.New("choose a supported ash provider")
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint != "" {
		address := endpoint
		if !strings.Contains(address, "://") {
			address = "http://" + address
		}
		u, err := url.Parse(address)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(address, "#") {
			return errors.New("enter an HTTP or HTTPS endpoint without credentials, a query, or a fragment")
		}
	}
	model := strings.TrimSpace(cfg.Model)
	if strings.ContainsAny(model, "\r\n\x00") {
		return errors.New("enter a model name on a single line")
	}

	content, err := readEnvironment(root)
	if err != nil {
		return err
	}
	updated, err := updateExports(content, map[string]string{
		ProviderKey: provider,
		EndpointKey: endpoint,
		ModelKey:    model,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	path := filepath.Join(root, FileName)
	if err := workspace.WriteFileAtomically(path, []byte(updated), 0o600); err != nil {
		return fmt.Errorf("write ash environment: %w", err)
	}
	if err := workspace.WriteFileAtomically(filepath.Join(root, FishFileName), RenderFish(updated), 0o600); err != nil {
		return fmt.Errorf("saved settings for Bash and Zsh, but could not update Fish settings: %w", err)
	}
	return nil
}

func readEnvironment(root string) (string, error) {
	path := filepath.Join(root, FileName)
	rootDir, err := os.OpenRoot(root)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = rootDir.Close() }()
	file, err := rootDir.Open(FileName)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file; edit it outside ash-terminal", path)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

var exportName = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

func updateExports(content string, values map[string]string) (string, error) {
	lines, managed, err := editableLines(content)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if managed || content == "" {
		b.WriteString(preamble)
	}
	for _, line := range lines {
		key, _, _ := splitExport(line)
		if _, edit := values[key]; !edit {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	for _, key := range []string{EndpointKey, ModelKey, ProviderKey} {
		if value := values[key]; value != "" {
			fmt.Fprintf(&b, "export %s=%s\n", key, Quote(value))
		}
	}
	return b.String(), nil
}

// A custom shell program is not safe to edit as line-based assignments.
func editableLines(content string) ([]string, bool, error) {
	body, managed := strings.CutPrefix(content, preamble)
	if body == "" {
		return nil, managed, nil
	}
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, raw, ok := splitExport(line)
		_, value, parsed := ParseExport(line)
		if !ok || !parsed || !exportName.MatchString(key) || !literalExport(raw, value) {
			return nil, false, fmt.Errorf("%s contains shell code beyond literal exports; edit it outside ash-terminal", FileName)
		}
	}
	return lines, managed, nil
}

func literalExport(raw, value string) bool {
	if raw == Quote(value) {
		return !strings.ContainsRune(value, 0)
	}
	if raw == `"`+value+`"` {
		return !strings.ContainsAny(value, "\"\\$`\r\n\x00")
	}
	return raw == value && !strings.ContainsAny(raw, " \t\r\n\x00\\'\"$`;&|<>()#*?[~")
}

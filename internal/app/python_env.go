// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jonconradt/ash/internal/localize"
)

const managedVenvDirName = "venv"

// provisionPythonEnv is indirected so tests can skip real virtualenv creation.
// Provisioning is synchronous so bundled tools are usable as soon as installation returns.
var provisionPythonEnv = provisionManagedPythonEnv

// managedBasePython finds a system Python interpreter without depending on an OS
// package manager. Python 3 is commonly exposed as python3 or python.
func managedBasePython() (string, error) {
	if override := strings.TrimSpace(os.Getenv("ASH_PYTHON")); override != "" {
		if _, err := execLookPath(override); err == nil {
			return override, nil
		}
	}
	for _, name := range []string{"python3", "python"} {
		if path, err := execLookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("python 3 interpreter not found")
}

// managedVenvPython returns the interpreter path inside the ash-managed virtualenv.
func managedVenvPython() (string, error) {
	root, err := ashDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, managedVenvDirName, "bin", "python3"), nil
}

// ashPythonInterpreter resolves the interpreter used for bundled Python tooling,
// preferring an explicit ASH_PYTHON override, then the managed venv, then system python3.
func ashPythonInterpreter() string {
	if override := strings.TrimSpace(os.Getenv("ASH_PYTHON")); override != "" {
		return override
	}
	venvPython, err := managedVenvPython()
	if err == nil {
		if managedVenvReady(venvPython) {
			return venvPython
		}
	}
	return "python3"
}

// pythonExecutionAvailable reports whether ash may expose and execute Python.
func pythonExecutionAvailable() bool {
	if strictSecurityModeEnabled() && !agentFrameworkModeEnabled() {
		return false
	}
	_, err := execLookPath(ashPythonInterpreter())
	return err == nil
}

// managedVenvReady avoids selecting a partially-created virtualenv. Python can leave
// bin/python3 behind when venv creation fails before ensurepip installs pip.
func managedVenvReady(venvPython string) bool {
	if info, err := os.Stat(venvPython); err != nil || info.IsDir() {
		return false
	}
	pipPath := filepath.Join(filepath.Dir(venvPython), "pip")
	info, err := os.Stat(pipPath)
	return err == nil && !info.IsDir()
}

// managedPythonScript resolves a bundled tool name to its installed script path.
func managedPythonScript(name string) (string, bool) {
	if !strings.HasSuffix(name, ".py") {
		return "", false
	}
	root, err := ashDataDir()
	if err != nil {
		return "", false
	}
	scriptPath := filepath.Join(root, "tools", name)
	info, err := os.Stat(scriptPath)
	if err != nil || info.IsDir() {
		return "", false
	}
	return scriptPath, true
}

func managedPythonInvocation(name string, args []string) ([]string, bool) {
	scriptPath, ok := managedPythonScript(name)
	if !ok {
		return nil, false
	}
	venvPython, err := managedVenvPython()
	if err == nil && !managedVenvReady(venvPython) {
		provisionPythonEnv(io.Discard)
	}
	return append([]string{ashPythonInterpreter(), scriptPath}, args...), true
}

// provisionManagedPythonEnv creates the managed virtualenv and installs bundled tool
// dependencies. Failures are reported but never abort the install: a user without
// python3, without the venv module, or without network access must still get a working shell.
func provisionManagedPythonEnv(stdout io.Writer) {
	requirements, err := readEmbeddedBootstrapAsset("ash_bootstrap/tools/requirements.txt")
	if err != nil || strings.TrimSpace(string(requirements)) == "" {
		return
	}
	basePython, err := managedBasePython()
	if err != nil {
		_, _ = fmt.Fprintln(stdout, localize.Format("install.python.setup_skipped", []any{err}))
		_, _ = fmt.Fprintln(stdout, localize.Text("install.python.install_runtime"))
		return
	}

	root, err := ashDataDir()
	if err != nil {
		_, _ = fmt.Fprintln(stdout, localize.Format("install.python.setup_skipped", []any{err}))
		return
	}
	venvDir := filepath.Join(root, managedVenvDirName)
	venvPython, err := managedVenvPython()
	if err != nil {
		_, _ = fmt.Fprintln(stdout, localize.Format("install.python.setup_skipped", []any{err}))
		return
	}

	if !managedVenvReady(venvPython) {
		if removeErr := os.RemoveAll(venvDir); removeErr != nil {
			_, _ = fmt.Fprintln(stdout, localize.Format("install.python.remove_incomplete", []any{removeErr}))
			return
		}
		if runErr := runProvisionCommand(stdout, basePython, "-m", "venv", venvDir); runErr != nil {
			_, _ = fmt.Fprintln(stdout, localize.Format("install.python.setup_skipped", []any{runErr}))
			_, _ = fmt.Fprintln(stdout, localize.Text("install.python.install_runtime"))
			return
		}
	}

	reqPath := filepath.Join(venvDir, "requirements.txt")
	if writeErr := os.WriteFile(reqPath, requirements, 0o600); writeErr != nil {
		_, _ = fmt.Fprintln(stdout, localize.Format("install.python.write_requirements_failed", []any{writeErr}))
		return
	}

	// Platforms without prebuilt wheels (FreeBSD in particular) build dependencies from
	// source here, which can run for minutes with no pip output because of --quiet.
	_, _ = fmt.Fprintln(stdout, localize.Text("install.python.installing_dependencies"))
	if runErr := runProvisionCommand(stdout, venvPython, "-m", "pip", "install", "--disable-pip-version-check", "--quiet", "-r", reqPath); runErr != nil {
		_, _ = fmt.Fprintln(stdout, localize.Format("install.python.dependencies_failed", []any{runErr}))
		_, _ = fmt.Fprintln(stdout, localize.Text("install.python.missing_libraries"))
		return
	}

	_, _ = fmt.Fprintln(stdout, localize.Format("install.python.ready", []any{venvDir}))
}

func runProvisionCommand(stdout io.Writer, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), provisionTimeout())
	defer cancel()
	cmd := execCommandContext(ctx, name, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		trimmed := strings.TrimSpace(string(output))
		if trimmed != "" {
			return fmt.Errorf("%s: %w: %s", name, err, firstLines(trimmed, 3))
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func provisionTimeout() time.Duration {
	return 10 * time.Minute
}

func firstLines(text string, limit int) string {
	lines := strings.Split(text, "\n")
	if len(lines) > limit {
		lines = lines[:limit]
	}
	return strings.Join(lines, "; ")
}

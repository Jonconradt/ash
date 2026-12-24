// Copyright (c) 2026 Jonathan L. Conradt
// SPDX-License-Identifier: MIT

package workspace

import (
	"os"
	"path/filepath"
)

// WriteFileAtomically replaces a workspace file with a complete new copy.
func WriteFileAtomically(destination string, content []byte, mode os.FileMode) error {
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".ash-atomic-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }() // #nosec G703 -- this is the unique temporary file created below.
	if err := temporary.Chmod(mode.Perm()); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, destination) // #nosec G703 -- callers provide app-owned destinations and the temp file is created beside it.
}

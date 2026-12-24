//go:build !windows

package main

import (
	"fmt"
	"math"

	"github.com/creack/pty"
)

func ptyWinsize(cols, rows int) (*pty.Winsize, error) {
	if cols < 1 || rows < 1 || cols > math.MaxUint16 || rows > math.MaxUint16 {
		return nil, fmt.Errorf("invalid terminal size: %dx%d", cols, rows)
	}
	// Bounds are checked immediately above.
	return &pty.Winsize{
		Cols: uint16(cols), // #nosec G115 -- cols is bounded to uint16.
		Rows: uint16(rows), // #nosec G115 -- rows is bounded to uint16.
	}, nil
}

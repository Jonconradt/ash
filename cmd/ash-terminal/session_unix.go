//go:build !windows

package main

import (
	"os"
	"os/exec"
	"sync"

	"github.com/creack/pty"
)

type unixSession struct {
	ptmx *os.File
	cmd  *exec.Cmd
	done chan struct{}
	once sync.Once
}

func startSession(cfg Config, cols, rows int, onOutput func([]byte)) (session, string, error) {
	name, args, label := commandFor(cfg)
	cmd := exec.Command(name, args...)
	cmd.Env = sessionEnv(cfg)
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, label, err
	}
	s := &unixSession{ptmx: ptmx, cmd: cmd, done: make(chan struct{})}
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				onOutput(chunk)
			}
			if err != nil {
				break
			}
		}
		_ = cmd.Wait()
		close(s.done)
	}()
	return s, label, nil
}

func (s *unixSession) Write(p []byte) (int, error) { return s.ptmx.Write(p) }

func (s *unixSession) Resize(cols, rows int) error {
	return pty.Setsize(s.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (s *unixSession) Close() error {
	var err error
	s.once.Do(func() {
		err = s.ptmx.Close()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	})
	return err
}

func (s *unixSession) Done() <-chan struct{} { return s.done }

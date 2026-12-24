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

func startSession(command tabCommand, cols, rows int, onOutput func([]byte)) (session, error) {
	// #nosec G204 -- command is the shell or explicit tab command chosen by the user.
	cmd := exec.Command(command.name, command.args...)
	cmd.Env = terminalSessionEnv()
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	size, err := ptyWinsize(cols, rows)
	if err != nil {
		return nil, err
	}
	ptmx, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return nil, err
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
	return s, nil
}

func (s *unixSession) Write(p []byte) (int, error) { return s.ptmx.Write(p) }

func (s *unixSession) Resize(cols, rows int) error {
	size, err := ptyWinsize(cols, rows)
	if err != nil {
		return err
	}
	return pty.Setsize(s.ptmx, size)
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

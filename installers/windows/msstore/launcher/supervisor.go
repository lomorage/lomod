package main

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

// ExitInfo describes how a lomod process ended.
type ExitInfo struct {
	Code      int
	Err       error
	Requested bool // stopped by the launcher
	Uptime    time.Duration
}

// Supervisor runs one lomod child. Unlike the PowerShell tray it only ever stops the
// process it started itself, never every process named lomod.
type Supervisor struct {
	ConsoleLog string
	OnExit     func(ExitInfo)

	mu       sync.Mutex
	cmd      *exec.Cmd
	done     chan struct{}
	stopping bool
}

func (s *Supervisor) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

func (s *Supervisor) Start(exe string, args []string, dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil {
		return nil
	}
	var out *os.File
	if s.ConsoleLog != "" {
		f, err := os.OpenFile(s.ConsoleLog, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err == nil {
			out = f
		}
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	if out != nil {
		cmd.Stdout, cmd.Stderr = out, out
	}
	cmd.SysProcAttr = hiddenProcAttr()
	if err := cmd.Start(); err != nil {
		if out != nil {
			out.Close()
		}
		return err
	}
	started := time.Now()
	done := make(chan struct{})
	s.cmd, s.done, s.stopping = cmd, done, false
	go func() {
		err := cmd.Wait()
		if out != nil {
			out.Close()
		}
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		s.mu.Lock()
		requested := s.stopping
		s.cmd, s.done = nil, nil
		s.mu.Unlock()
		close(done)
		if s.OnExit != nil {
			s.OnExit(ExitInfo{Code: code, Err: err, Requested: requested, Uptime: time.Since(started)})
		}
	}()
	return nil
}

var errStopTimeout = errors.New("lomod did not exit in time")

func (s *Supervisor) Stop(timeout time.Duration) error {
	s.mu.Lock()
	cmd, done := s.cmd, s.done
	if cmd == nil {
		s.mu.Unlock()
		return nil
	}
	s.stopping = true
	s.mu.Unlock()
	// The PowerShell tray also force-stops lomod (Stop-Process -Force).
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		return errStopTimeout
	}
}

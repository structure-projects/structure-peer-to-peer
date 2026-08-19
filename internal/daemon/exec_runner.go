//go:build darwin || linux

package daemon

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// execRunner is the real Runner, backed by os/exec and POSIX signals.
type execRunner struct{}

// NewExecRunner returns a Runner that starts real processes.
func NewExecRunner() Runner { return execRunner{} }

func (execRunner) Start(_ context.Context, cmd Command) (int, error) {
	if err := os.MkdirAll(filepath.Dir(cmd.LogFile), 0o755); err != nil {
		return 0, fmt.Errorf("daemon: create log directory: %w", err)
	}
	logFile, err := os.OpenFile(cmd.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return 0, fmt.Errorf("daemon: open log file %s: %w", cmd.LogFile, err)
	}
	defer func() { _ = logFile.Close() }() // the child holds its own descriptor

	// Deliberately not exec.CommandContext: the daemon must outlive this
	// short-lived CLI process. Setsid detaches it from our session so it does
	// not die with the terminal.
	proc := exec.Command(cmd.Path, cmd.Args...)
	proc.Stdout = logFile
	proc.Stderr = logFile
	proc.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := proc.Start(); err != nil {
		return 0, fmt.Errorf("daemon: start %s: %w", cmd.Path, err)
	}
	pid := proc.Process.Pid

	// Release so we neither wait nor leave a zombie behind. Note it does not break
	// the parent link: a daemon that exits while this process is still alive stays a
	// zombie, and Alive() reports zombies as alive. Harmless in practice because the
	// CLI exits right after start (init then reaps), and stop/kill-all always run in
	// a different process.
	if err := proc.Process.Release(); err != nil {
		return pid, fmt.Errorf("daemon: release %s: %w", cmd.Path, err)
	}
	return pid, nil
}

func (execRunner) Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	// Signal 0 checks for existence without delivering anything. EPERM means the
	// process exists but belongs to someone else.
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func (execRunner) Signal(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return fmt.Errorf("daemon: refusing to signal pid %d", pid)
	}
	if err := syscall.Kill(pid, sig); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return ErrNotRunning
		}
		return fmt.Errorf("daemon: signal %d to pid %d: %w", sig, pid, err)
	}
	return nil
}

func (execRunner) Find(ctx context.Context, name string) ([]int, error) {
	out, err := exec.CommandContext(ctx, "pgrep", "-x", name).Output()
	if err != nil {
		// pgrep exits 1 when nothing matched, which is not an error here.
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("daemon: pgrep %s: %w", name, err)
	}

	var pids []int
	s := bufio.NewScanner(strings.NewReader(string(out)))
	for s.Scan() {
		pid, err := strconv.Atoi(strings.TrimSpace(s.Text()))
		if err == nil && pid > 0 {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

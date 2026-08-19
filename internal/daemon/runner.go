package daemon

import (
	"context"
	"syscall"
)

// Command describes a detached process launch.
type Command struct {
	Path string
	Args []string
	// LogFile receives stdout and stderr, appended.
	LogFile string
}

// Runner is the process-level seam. Faking it lets the supervisor be tested
// without a real tailscaled or root privileges.
type Runner interface {
	// Start launches the command in its own session and returns its pid without
	// waiting for it.
	Start(ctx context.Context, cmd Command) (int, error)
	// Alive reports whether the pid refers to a live process.
	Alive(pid int) bool
	Signal(pid int, sig syscall.Signal) error
	// Find returns the pids of running processes with the given executable name.
	Find(ctx context.Context, name string) ([]int, error)
}

// Package daemon owns the tailscaled process lifecycle: the only part of this
// codebase that needs root.
package daemon

import (
	"context"
	"errors"
	"time"
)

// ErrNotRunning reports that no daemon was found. Stop treats it as success,
// which is what makes stop idempotent.
var ErrNotRunning = errors.New("tailscaled is not running")

// DefaultReadyTimeout bounds the wait for tailscaled to come up. Inherited from
// the reference shell implementation.
const DefaultReadyTimeout = 10 * time.Second

// StartOptions carries the per-invocation settings. Paths come from the
// supervisor's PlatformDirs, so they cannot drift between start and stop.
type StartOptions struct {
	// Executable is the absolute path to tailscaled.
	Executable string
	Port       int
	// Userspace runs the daemon without a tunnel interface. It is the only way to
	// run on a host with no /dev/net/tun and no privilege to create one —
	// containers, and CI runners that cannot open a utun device. Routing is then
	// confined to the daemon's own userspace stack, so it is not a general
	// substitute for a real tunnel.
	Userspace bool
	// ReadyTimeout defaults to DefaultReadyTimeout when zero.
	ReadyTimeout time.Duration
}

// State is a snapshot of the daemon as observed on the host.
type State struct {
	Running      bool   `json:"running"`
	PID          int    `json:"pid,omitempty"`
	Socket       string `json:"socket"`
	SocketExists bool   `json:"socketExists"`
}

// Ready reports whether the daemon can actually serve CLI requests. Both halves
// matter: a live process with no socket is the failure mode that makes the next
// start hang.
func (s State) Ready() bool { return s.Running && s.SocketExists }

// Supervisor manages the tailscaled process.
type Supervisor interface {
	Start(ctx context.Context, opts StartOptions) (State, error)
	Stop(ctx context.Context) error
	State(ctx context.Context) (State, error)
	// KillAll is the escape hatch for a wedged host: terminate every tailscaled
	// it can find, then remove the leftovers that would block the next start.
	KillAll(ctx context.Context) error
	// EnsureLegacySymlink points the well-known socket path at our socket, for
	// tailscale CLI invocations that do not set TAILSCALE_SOCKET.
	EnsureLegacySymlink(ctx context.Context) error
}

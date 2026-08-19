// Package p2papi is the published contract of this client.
//
// Everything else lives under internal/, which means the Phase 2 Tauri sidecar and
// the mobile shims can only depend on what is declared here. Keeping that surface
// narrow is what allows the supervisor, the path layer and the provisioning seam
// to keep changing without breaking an embedder.
package p2papi

import "context"

// APIVersion is stamped into every response envelope. Consumers should refuse a
// version they do not recognise rather than guess at the payload shape.
const APIVersion = "v1alpha1"

// Service is the whole client, as seen by a GUI or another program.
//
// The same interface is implemented in-process today by internal/controller and
// will be implemented over a unix socket in Phase 2, when an unprivileged tray app
// needs to drive a privileged helper. Nothing here assumes which one it is.
type Service interface {
	// Start brings up tailscaled and authenticates the node. It is idempotent:
	// calling it on a running node re-applies the configuration.
	Start(ctx context.Context) error
	// Stop disconnects and stops the daemon.
	Stop(ctx context.Context) error
	// Restart is Stop followed by Start, and succeeds even if nothing was running.
	Restart(ctx context.Context) error
	// Status reports what the node is doing right now. It requires no privileges.
	Status(ctx context.Context) (*Status, error)
	// Diagnose collects the facts needed to explain a failure: resolved paths,
	// binary locations, daemon state and control-plane reachability.
	Diagnose(ctx context.Context) (*Diagnostics, error)
	// KillAll terminates every tailscaled on the host and clears the socket and pid
	// file. It is the recovery path for the one state Start cannot resolve on its
	// own: a live daemon with no socket. A GUI needs this as much as the CLI does,
	// so it belongs in the contract rather than behind a shell.
	KillAll(ctx context.Context) error
	// FixSymlink repoints the well-known socket path at this node's socket. Only
	// third-party tooling that runs a bare `tailscale` depends on it; this client
	// always passes --socket explicitly.
	FixSymlink(ctx context.Context) error
}

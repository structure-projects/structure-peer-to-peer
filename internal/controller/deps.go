// Package controller is the single orchestration point of the client. Every entry
// point — the CLI today, a socket server in Phase 2 — drives the mesh through this
// facade, so the sequence of steps exists in exactly one place.
package controller

import (
	"context"

	"github.com/structure-projects/structure-peer-to-peer/internal/tsclient"
)

// TailscaleCLI is the controller's view of the `tailscale` command. It is declared
// here rather than in tsclient because the consumer decides what it needs, which is
// also what lets orchestration be tested without a real binary.
type TailscaleCLI interface {
	Up(ctx context.Context, cfg tsclient.UpConfig) error
	Down(ctx context.Context) error
	Status(ctx context.Context) (*tsclient.Status, error)
	Version(ctx context.Context) (string, error)
}

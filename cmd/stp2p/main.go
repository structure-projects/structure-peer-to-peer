// Command stp2p is the CLI for the private peer-to-peer mesh client. It contains
// assembly and presentation only: every decision lives in internal/controller, so
// the Phase 2 desktop shell gets identical behaviour without going through argv.
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
)

// Injected by the Makefile via -ldflags.
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

func main() {
	// A Ctrl-C during `start` must cancel the readiness wait rather than leave the
	// terminal wedged; the daemon itself is detached and survives on purpose.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	root := newRootCommand(buildInfo{Version: version, Commit: commit, BuildDate: buildDate})
	if err := root.ExecuteContext(ctx); err != nil {
		// errHandled means the failure was already reported in the requested
		// format, so cobra must not print it a second time.
		if !errors.Is(err, errHandled) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

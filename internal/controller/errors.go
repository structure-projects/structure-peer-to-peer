package controller

import (
	"errors"

	"github.com/structure-projects/structure-peer-to-peer/internal/binary"
	"github.com/structure-projects/structure-peer-to-peer/internal/daemon"
	"github.com/structure-projects/structure-peer-to-peer/internal/provision"
	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

// ErrorCode maps an internal error onto the stable code in the JSON envelope. It
// lives here rather than in cmd/ so both the CLI and the Phase 2 socket server
// classify failures identically.
func ErrorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNeedsRoot):
		return p2papi.CodeNeedsRoot
	case errors.Is(err, provision.ErrMissingAuthKey):
		return p2papi.CodeMissingAuthKey
	case errors.Is(err, provision.ErrNotImplemented):
		return p2papi.CodeNotImplemented
	case errors.Is(err, binary.ErrNotFound):
		return p2papi.CodeBinaryNotFound
	case errors.Is(err, daemon.ErrNotRunning):
		return p2papi.CodeNotRunning
	default:
		return p2papi.CodeInternal
	}
}

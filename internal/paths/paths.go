// Package paths resolves the on-disk locations tailscaled needs, applying any
// platform-specific rewriting after user overrides have been merged in.
package paths

import (
	"path/filepath"
	"strings"
)

// Default locations, matching the reference shell implementation.
const (
	DefaultStateDir = "/var/lib/tailscale"
	DefaultRunDir   = "/var/run/tailscale"
	DefaultLogFile  = "/var/log/tailscale.log"

	socketName = "tailscaled.sock"
	pidName    = "tailscaled.pid"

	// LegacySocket is where older tailscale CLI builds look for the daemon
	// socket when TAILSCALE_SOCKET is unset. We keep a symlink there.
	LegacySocket = "/var/run/tailscaled.socket"
)

// Overrides carries user-supplied path settings. Empty fields fall back to the
// defaults above.
type Overrides struct {
	StateDir string
	RunDir   string
	LogFile  string
}

// PlatformDirs is the fully resolved set of paths every other package consumes.
type PlatformDirs struct {
	StateDir      string
	StateFile     string
	RunDir        string
	Socket        string
	PidFile       string
	LogFile       string
	LegacySymlink string
}

// Resolve merges overrides over the defaults and then hands the result to the
// platform hook. Ordering matters: the macOS rewrite must run last, otherwise a
// user who explicitly passes /private/var/... would see it mangled again.
func Resolve(o Overrides) (PlatformDirs, error) {
	stateDir := firstNonEmpty(o.StateDir, DefaultStateDir)
	runDir := firstNonEmpty(o.RunDir, DefaultRunDir)
	logFile := firstNonEmpty(o.LogFile, DefaultLogFile)

	dirs := PlatformDirs{
		StateDir:      stateDir,
		StateFile:     filepath.Join(stateDir, "tailscaled.state"),
		RunDir:        runDir,
		Socket:        filepath.Join(runDir, socketName),
		PidFile:       filepath.Join(runDir, pidName),
		LogFile:       logFile,
		LegacySymlink: LegacySocket,
	}

	return platformize(dirs)
}

// privatePrefix implements the macOS firmlink rewrite: /var is a symlink to
// /private/var, and tailscaled reports the resolved path, so comparisons and
// socket lookups must use the resolved form. Already-rewritten paths are left
// alone, which makes this idempotent.
func privatePrefix(p string) string {
	if p == "/var" || strings.HasPrefix(p, "/var/") {
		return "/private" + p
	}
	return p
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

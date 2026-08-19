//go:build darwin

package paths

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveRewritesVarOnDarwin(t *testing.T) {
	dirs, err := Resolve(Overrides{})
	require.NoError(t, err)

	assert.Equal(t, "/private/var/lib/tailscale", dirs.StateDir)
	assert.Equal(t, "/private/var/lib/tailscale/tailscaled.state", dirs.StateFile)
	assert.Equal(t, "/private/var/run/tailscale", dirs.RunDir)
	assert.Equal(t, "/private/var/run/tailscale/tailscaled.sock", dirs.Socket)
	assert.Equal(t, "/private/var/run/tailscale/tailscaled.pid", dirs.PidFile)
	assert.Equal(t, "/private/var/log/tailscale.log", dirs.LogFile)
	assert.Equal(t, "/private/var/run/tailscaled.socket", dirs.LegacySymlink)
}

// A user who already spells out the resolved form must not get it rewritten a
// second time.
func TestResolveDoesNotDoubleRewriteExplicitPrivatePaths(t *testing.T) {
	dirs, err := Resolve(Overrides{
		StateDir: "/private/var/lib/tailscale",
		RunDir:   "/private/var/run/tailscale",
	})
	require.NoError(t, err)

	assert.Equal(t, "/private/var/lib/tailscale", dirs.StateDir)
	assert.Equal(t, "/private/var/run/tailscale/tailscaled.sock", dirs.Socket)
}

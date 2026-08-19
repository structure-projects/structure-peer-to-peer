//go:build linux

package paths

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolvePassesVarThroughOnLinux(t *testing.T) {
	dirs, err := Resolve(Overrides{})
	require.NoError(t, err)

	assert.Equal(t, "/var/lib/tailscale", dirs.StateDir)
	assert.Equal(t, "/var/lib/tailscale/tailscaled.state", dirs.StateFile)
	assert.Equal(t, "/var/run/tailscale", dirs.RunDir)
	assert.Equal(t, "/var/run/tailscale/tailscaled.sock", dirs.Socket)
	assert.Equal(t, "/var/run/tailscale/tailscaled.pid", dirs.PidFile)
	assert.Equal(t, "/var/log/tailscale.log", dirs.LogFile)
	assert.Equal(t, "/var/run/tailscaled.socket", dirs.LegacySymlink)
}

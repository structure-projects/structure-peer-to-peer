package paths

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrivatePrefix(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"run dir", "/var/run/tailscale", "/private/var/run/tailscale"},
		{"state dir", "/var/lib/tailscale", "/private/var/lib/tailscale"},
		{"log file", "/var/log/tailscale.log", "/private/var/log/tailscale.log"},
		{"bare var", "/var", "/private/var"},
		{"already rewritten is untouched", "/private/var/run/tailscale", "/private/var/run/tailscale"},
		{"unrelated absolute path", "/tmp/tailscale", "/tmp/tailscale"},
		{"prefix must be a full segment", "/variant/tailscale", "/variant/tailscale"},
		{"relative path", "var/run", "var/run"},
		{"empty", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, privatePrefix(tc.in))
		})
	}
}

func TestPrivatePrefixIsIdempotent(t *testing.T) {
	once := privatePrefix("/var/run/tailscale")
	assert.Equal(t, once, privatePrefix(once))
}

// Overrides are resolved before any platform rewriting, so paths outside /var
// come back exactly as supplied on every supported platform.
func TestResolveHonoursOverrides(t *testing.T) {
	dirs, err := Resolve(Overrides{
		StateDir: "/tmp/stp2p/state",
		RunDir:   "/tmp/stp2p/run",
		LogFile:  "/tmp/stp2p/tailscale.log",
	})
	require.NoError(t, err)

	assert.Equal(t, "/tmp/stp2p/state", dirs.StateDir)
	assert.Equal(t, "/tmp/stp2p/state/tailscaled.state", dirs.StateFile)
	assert.Equal(t, "/tmp/stp2p/run", dirs.RunDir)
	assert.Equal(t, "/tmp/stp2p/run/tailscaled.sock", dirs.Socket)
	assert.Equal(t, "/tmp/stp2p/run/tailscaled.pid", dirs.PidFile)
	assert.Equal(t, "/tmp/stp2p/tailscale.log", dirs.LogFile)
}

func TestResolveDerivesSocketFromOverriddenRunDir(t *testing.T) {
	dirs, err := Resolve(Overrides{RunDir: "/tmp/stp2p/run"})
	require.NoError(t, err)

	assert.Equal(t, "/tmp/stp2p/run/tailscaled.sock", dirs.Socket)
	assert.Equal(t, "/tmp/stp2p/run/tailscaled.pid", dirs.PidFile)
}

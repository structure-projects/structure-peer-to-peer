package tsclient

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return data
}

// status_needslogin.json was captured from a real tailscaled 1.92.3, so this
// pins the DTO against the shape the shipped binary actually emits.
func TestParseStatusNeedsLoginFixture(t *testing.T) {
	status, err := ParseStatus(fixture(t, "status_needslogin.json"))
	require.NoError(t, err)

	assert.Equal(t, StateNeedsLogin, status.BackendState)
	assert.True(t, status.NeedsLogin())
	assert.False(t, status.Connected())
	assert.Equal(t, "1.92.3-t9a08e8f1c", status.Version)
	assert.Equal(t, "MacBookPro.lan", status.Self.HostName)
	assert.Empty(t, status.IPv4())
	assert.Equal(t, []string{"Tailscale is stopped."}, status.Health)
	assert.Empty(t, status.Peers)
}

func TestParseStatusRunningFixture(t *testing.T) {
	status, err := ParseStatus(fixture(t, "status_running.json"))
	require.NoError(t, err)

	assert.Equal(t, StateRunning, status.BackendState)
	assert.True(t, status.Connected())
	assert.False(t, status.NeedsLogin())
	assert.Equal(t, "100.64.0.7", status.IPv4(), "IPv6 addresses must not be reported as the IPv4")
	assert.Equal(t, "structured.internal", status.MagicDNSSuffix)
	assert.Equal(t, "macbookpro.structured.internal", status.Self.DNSName, "trailing dot is trimmed")
	assert.True(t, status.Self.Online)

	require.Len(t, status.Peers, 2)
	gateway := status.Peers["nodekey:2222222222222222222222222222222222222222222222222222222222222222"]
	assert.Equal(t, "netgateway", gateway.HostName)
	assert.Equal(t, []string{"172.24.0.0/16"}, gateway.PrimaryRoutes, "gateway routes drive deployment verification")
	assert.True(t, gateway.Online)
	assert.False(t, status.Peers["nodekey:3333333333333333333333333333333333333333333333333333333333333333"].Online)
}

func TestParseStatusRejectsGarbage(t *testing.T) {
	_, err := ParseStatus([]byte("failed to connect to local tailscaled"))
	require.Error(t, err)
}

// A well-formed JSON document that is not a status must not be accepted as an
// empty status.
func TestParseStatusRejectsJSONWithoutBackendState(t *testing.T) {
	_, err := ParseStatus([]byte(`{"Version":"1.92.3"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BackendState")
}

func TestIPv4PrefersSelfThenTopLevel(t *testing.T) {
	status := &Status{TailscaleIPs: []string{"fd7a:115c:a1e0::7", "100.64.0.8"}}
	assert.Equal(t, "100.64.0.8", status.IPv4())

	status.Self.TailscaleIPs = []string{"100.64.0.7"}
	assert.Equal(t, "100.64.0.7", status.IPv4())
}

func TestAdvertisedRoutes(t *testing.T) {
	status := &Status{Self: Peer{PrimaryRoutes: []string{"172.24.0.0/16"}}}
	assert.Equal(t, []string{"172.24.0.0/16"}, status.AdvertisedRoutes())
}

func newTestClient(t *testing.T, out []byte, runErr error) (*Client, *[][]string) {
	t.Helper()

	var calls [][]string
	c := New("/opt/bin/tailscale", "/tmp/ts.sock", nil)
	c.run = func(_ context.Context, name string, args []string) ([]byte, error) {
		assert.Equal(t, "/opt/bin/tailscale", name)
		calls = append(calls, args)
		return out, runErr
	}
	return c, &calls
}

// Every subcommand must carry the socket flag; without it the CLI silently talks
// to whatever daemon owns /var/run/tailscaled.socket.
func TestEverySubcommandTargetsTheConfiguredSocket(t *testing.T) {
	c, calls := newTestClient(t, fixture(t, "status_running.json"), nil)
	ctx := context.Background()

	require.NoError(t, c.Up(ctx, UpConfig{AuthKey: "tskey-auth-x"}))
	require.NoError(t, c.Down(ctx))
	_, err := c.Status(ctx)
	require.NoError(t, err)

	require.Len(t, *calls, 3)
	for _, args := range *calls {
		require.NotEmpty(t, args)
		assert.Equal(t, "--socket=/tmp/ts.sock", args[0])
	}
}

// The CLI exits non-zero when merely disconnected while still printing a full
// document; the body has to win over the exit code.
func TestStatusPrefersParsableOutputOverExitCode(t *testing.T) {
	c, _ := newTestClient(t, fixture(t, "status_needslogin.json"), errors.New("exit status 1"))

	status, err := c.Status(context.Background())
	require.NoError(t, err)
	assert.True(t, status.NeedsLogin())
}

func TestStatusReportsCommandFailureWhenOutputIsUnparsable(t *testing.T) {
	c, _ := newTestClient(t, []byte("failed to connect to local tailscaled"), errors.New("exit status 1"))

	_, err := c.Status(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to connect")
}

func TestUpPropagatesFailureWithOutput(t *testing.T) {
	c, _ := newTestClient(t, []byte("backend error: invalid key"), errors.New("exit status 1"))

	err := c.Up(context.Background(), UpConfig{AuthKey: "tskey-auth-bad"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid key")
	assert.NotContains(t, err.Error(), "tskey-auth-bad", "the key must not leak into errors")
}

func TestVersionReturnsFirstLine(t *testing.T) {
	c, _ := newTestClient(t, []byte("1.92.3\n  tailscale commit: abc\n"), nil)

	version, err := c.Version(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "1.92.3", version)
}

func TestExecRequiresExecutable(t *testing.T) {
	c := New("", "/tmp/ts.sock", nil)

	err := c.Down(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "executable is not set")
}

// Refusing beats guessing: with no socket the CLI would fall back to the
// well-known path and could reach a system-installed daemon instead of ours.
func TestClientRefusesToRunWithoutASocket(t *testing.T) {
	c := New("/opt/bin/tailscale", "", nil)
	ran := false
	c.run = func(context.Context, string, []string) ([]byte, error) {
		ran = true
		return nil, nil
	}
	ctx := context.Background()

	require.ErrorContains(t, c.Down(ctx), "socket is not set")
	require.ErrorContains(t, c.Up(ctx, UpConfig{}), "socket is not set")
	_, err := c.Status(ctx)
	require.ErrorContains(t, err, "socket is not set")

	assert.False(t, ran, "no command may reach the host")
}

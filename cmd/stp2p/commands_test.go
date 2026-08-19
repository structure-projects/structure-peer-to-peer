package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

func execute(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var out, errBuf bytes.Buffer
	root := newRootCommand(buildInfo{Version: "0.1.0-test", Commit: "abc123", BuildDate: "2026-08-18"})
	root.SetOut(&out)
	root.SetErr(&errBuf)
	root.SetArgs(args)

	err = root.Execute()
	return out.String(), errBuf.String(), err
}

func TestHelpListsEverySubcommand(t *testing.T) {
	stdout, _, err := execute(t, "--help")
	require.NoError(t, err)

	for _, name := range []string{"start", "stop", "restart", "status", "ps", "debug", "kill-all", "fix-symlink", "config", "version"} {
		assert.Contains(t, stdout, name)
	}
}

func TestVersionJSONCarriesTheAPIVersion(t *testing.T) {
	stdout, _, err := execute(t, "version", "--json")
	require.NoError(t, err)

	var resp struct {
		APIVersion string `json:"apiVersion"`
		OK         bool   `json:"ok"`
		Data       struct {
			Version    string `json:"version"`
			APIVersion string `json:"apiVersion"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &resp))

	assert.Equal(t, p2papi.APIVersion, resp.APIVersion)
	assert.True(t, resp.OK)
	assert.Equal(t, "0.1.0-test", resp.Data.Version)
	assert.Equal(t, p2papi.APIVersion, resp.Data.APIVersion)
}

// The tests do not run as root, which makes this the reliable way to check that
// the gate is wired into the CLI at all.
func TestMutatingCommandsAreGatedOnRoot(t *testing.T) {
	for _, name := range []string{"start", "stop", "restart", "kill-all", "fix-symlink"} {
		t.Run(name, func(t *testing.T) {
			_, stderr, err := execute(t, name)

			require.ErrorIs(t, err, errHandled)
			assert.Contains(t, stderr, "must run as root")
			assert.Contains(t, stderr, "hint:")
		})
	}
}

// A failure still has to be a valid envelope on stdout, or a GUI consumer has to
// parse stderr to find out what happened.
func TestFailureIsReportedAsAnEnvelopeInJSONMode(t *testing.T) {
	stdout, stderr, err := execute(t, "start", "--json")

	require.ErrorIs(t, err, errHandled)
	assert.Empty(t, stderr)

	var resp p2papi.Response
	require.NoError(t, json.Unmarshal([]byte(stdout), &resp))
	assert.False(t, resp.OK)
	require.NotNil(t, resp.Error)
	assert.Equal(t, p2papi.CodeNeedsRoot, resp.Error.Code)
}

func TestConfigCommandRedactsTheAuthKey(t *testing.T) {
	stdout, _, err := execute(t, "config", "--json", "--auth-key", "tskey-auth-topsecret")
	require.NoError(t, err)

	assert.NotContains(t, stdout, "topsecret")
	assert.Contains(t, stdout, "REDACTED")
}

func TestInvalidConfigIsRejectedBeforeAnythingRuns(t *testing.T) {
	// A client that advertises routes is the cross-check that keeps client and
	// gateway on one code path.
	_, stderr, err := execute(t, "status", "--advertise-routes", "172.24.0.0/16")

	require.ErrorIs(t, err, errHandled)
	assert.Contains(t, stderr, "config: invalid")
	assert.Contains(t, stderr, "advertiseRoutes")
}

func TestUnknownFlagsAreNotSilentlyIgnored(t *testing.T) {
	_, _, err := execute(t, "status", "--nope")

	require.Error(t, err)
	assert.NotErrorIs(t, err, errHandled, "cobra should report usage errors itself")
}

func TestBooleanFlagsOnlyApplyWhenTyped(t *testing.T) {
	// --accept-routes defaults to true; not typing it must leave the config layer
	// in charge rather than forcing the flag default over the file.
	root := newRootCommand(buildInfo{})
	require.False(t, root.PersistentFlags().Changed("accept-routes"))

	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs([]string{"config", "--json", "--accept-dns"})
	require.NoError(t, root.Execute())

	var resp struct {
		Data struct {
			Tailscale struct {
				AcceptDNS bool `json:"acceptDns"`
			} `json:"tailscale"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &resp))
	assert.True(t, resp.Data.Tailscale.AcceptDNS)
}

func TestSubcommandsRejectPositionalArguments(t *testing.T) {
	_, _, err := execute(t, "status", "extra")

	require.Error(t, err)
}

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/structure-projects/structure-peer-to-peer/internal/config"
	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

func render(t *testing.T, data any, successMessage string) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, renderText(&buf, data, successMessage))
	return buf.String()
}

func TestRenderTextSuccessMessageOnly(t *testing.T) {
	assert.Equal(t, "started\n", render(t, nil, "started"))
	assert.Empty(t, render(t, nil, ""))
}

func TestRenderStatusReportsEveryDecisionField(t *testing.T) {
	status := &p2papi.Status{
		Mode:             "gateway",
		LoginServer:      "https://control.example.invalid",
		DaemonRunning:    true,
		PID:              4242,
		Socket:           "/private/var/run/tailscale/tailscaled.sock",
		BackendState:     "Running",
		Connected:        true,
		Hostname:         "netgateway",
		DNSName:          "netgateway.mesh.ts.net.",
		IPv4:             "100.64.0.7",
		AdvertisedRoutes: []string{"172.24.0.0/16", "10.8.0.0/24"},
		TailscaleVersion: "1.92.3",
		Health:           []string{"router: no default route"},
	}

	out := render(t, status, "")

	for _, want := range []string{
		"state:", "connected",
		"mode:", "gateway",
		"hostname:", "netgateway",
		"ipv4:", "100.64.0.7",
		"login server:", "https://control.example.invalid",
		"daemon:", "running (pid 4242)",
		"socket:", "/private/var/run/tailscale/tailscaled.sock",
		"tailscale:", "1.92.3",
		"advertising:", "172.24.0.0/16, 10.8.0.0/24",
		"health: router: no default route",
	} {
		assert.Contains(t, out, want)
	}
}

// A stopped node must not claim a state it does not have, and must not print an
// "advertising" row it has no value for.
func TestRenderStatusStopped(t *testing.T) {
	out := render(t, &p2papi.Status{Mode: "client", BackendState: "Stopped"}, "")

	assert.Contains(t, out, "state:")
	assert.Contains(t, out, "stopped")
	assert.Contains(t, out, "daemon:")
	assert.NotContains(t, out, "advertising")
	assert.NotContains(t, out, "peers")
	// Empty fields render as a dash rather than a blank column.
	assert.Contains(t, out, "-")
}

func TestRenderStatusPeerTable(t *testing.T) {
	status := &p2papi.Status{
		Mode:         "client",
		BackendState: "Running",
		Peers: []p2papi.Peer{
			{Hostname: "netgateway", IPv4: "100.64.0.7", OS: "linux", Online: true, Routes: []string{"172.24.0.0/16"}},
			{Hostname: "laptop", Online: false},
		},
	}

	out := render(t, status, "")

	assert.Contains(t, out, "peers (2)")
	assert.Contains(t, out, "HOST")
	assert.Contains(t, out, "ROUTES")
	assert.Contains(t, out, "online")
	assert.Contains(t, out, "offline")
	assert.Contains(t, out, "172.24.0.0/16")

	// The peer with no address must still occupy the column with a placeholder,
	// otherwise the table silently shifts.
	laptop := lineContaining(t, out, "laptop")
	assert.Contains(t, laptop, "-")
}

func TestRenderStatusSuccessMessagePrecedesTheTable(t *testing.T) {
	out := render(t, &p2papi.Status{BackendState: "Running"}, "connected")
	assert.True(t, strings.HasPrefix(out, "connected\n\n"), "got %q", out)
}

func TestRenderDaemonOmitsUnknownPID(t *testing.T) {
	running := render(t, p2papi.Daemon{Running: true, PID: 99, SocketExists: true, LegacySymlink: "/var/run/tailscaled.socket"}, "")
	assert.Contains(t, running, "running:")
	assert.Contains(t, running, "true")
	assert.Contains(t, running, "pid:")
	assert.Contains(t, running, "99")
	assert.Contains(t, running, "legacy symlink:")

	stopped := render(t, p2papi.Daemon{}, "")
	assert.Contains(t, stopped, "false")
	assert.NotContains(t, stopped, "pid:")
	assert.NotContains(t, stopped, "legacy symlink:")
}

func TestRenderDiagnosticsPutsProblemsLast(t *testing.T) {
	diag := &p2papi.Diagnostics{
		ClientVersion: "dev",
		Platform:      "darwin/arm64",
		Mode:          "client",
		Provisioner:   "manual",
		LoginServer:   "https://control.example.invalid",
		Paths:         p2papi.Paths{StateFile: "/s/tailscaled.state", Socket: "/r/tailscaled.sock"},
		Binaries: []p2papi.Binary{
			{Name: "tailscale", Path: "/opt/bin/tailscale", Found: true},
			{Name: "tailscaled", Found: false, Error: "not found"},
		},
		Daemon:   p2papi.Daemon{Running: true, PID: 7},
		Status:   &p2papi.Status{BackendState: "NeedsLogin"},
		Problems: []string{"tailscaled binary is missing; run make deps"},
	}

	out := render(t, diag, "")

	assert.Contains(t, out, "paths")
	assert.Contains(t, out, "binaries")
	assert.Contains(t, out, "NOT FOUND", "a missing binary must be obvious, not an empty cell")
	assert.Contains(t, out, "/opt/bin/tailscale")
	assert.Contains(t, out, "problems (1)")
	assert.Contains(t, out, "- tailscaled binary is missing; run make deps")

	// Problems are the reason an operator ran debug, so nothing may follow them.
	assert.Less(t, strings.Index(out, "binaries"), strings.Index(out, "problems (1)"))
	assert.True(t, strings.HasSuffix(out, "run make deps\n"), "got tail %q", tail(out))
}

func TestRenderDiagnosticsHealthyNodeSaysSo(t *testing.T) {
	out := render(t, &p2papi.Diagnostics{ClientVersion: "dev"}, "")
	assert.Contains(t, out, "no problems detected")
	assert.NotContains(t, out, "problems (")
	// Status is omitted entirely rather than printed empty when it could not be read.
	assert.NotContains(t, out, "\nstatus\n")
}

func TestRenderConfigShowsEveryKnob(t *testing.T) {
	cfg := config.Defaults()
	cfg.Tailscale.AdvertiseRoutes = nil
	cfg.Provision.Manual.AuthKey = "REDACTED"

	out := render(t, &cfg, "")

	for _, want := range []string{
		"apiVersion:", "mode:", "provisioner:",
		"tailscale.loginServer:", "tailscale.port:", "tailscale.acceptRoutes:",
		"tailscale.advertiseRoutes:", "tailscale.userspace:",
		"provision.manual.authKey:", "REDACTED",
		"provision.file.path:", "provision.backend.baseUrl:",
	} {
		assert.Contains(t, out, want)
	}
	// An empty list is a dash, not "[]".
	assert.NotContains(t, out, "[]")
}

func TestRenderBuildInfo(t *testing.T) {
	out := render(t, buildInfo{Version: "v0.1.0", Commit: "abc1234", BuildDate: "2026-08-18T00:00:00Z", APIVersion: "v1alpha1"}, "")
	assert.Equal(t, "stp2p v0.1.0 (abc1234, built 2026-08-18T00:00:00Z, api v1alpha1)\n", out)
}

func TestRenderTextFallsBackToFormatting(t *testing.T) {
	assert.Equal(t, "42\n", render(t, 42, ""))
}

func TestStateLabelPrefersConnected(t *testing.T) {
	assert.Equal(t, "connected", stateLabel(&p2papi.Status{Connected: true, BackendState: "Running"}))
	assert.Equal(t, "needslogin", stateLabel(&p2papi.Status{BackendState: "NeedsLogin"}))
	assert.Empty(t, stateLabel(&p2papi.Status{}))
}

func TestDaemonLabel(t *testing.T) {
	assert.Equal(t, "stopped", daemonLabel(&p2papi.Status{PID: 5}))
	assert.Equal(t, "running", daemonLabel(&p2papi.Status{DaemonRunning: true}))
	assert.Equal(t, "running (pid 5)", daemonLabel(&p2papi.Status{DaemonRunning: true, PID: 5}))
}

func lineContaining(t *testing.T, out, needle string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	t.Fatalf("no line containing %q in:\n%s", needle, out)
	return ""
}

func tail(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	return lines[len(lines)-1]
}

package controller

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/structure-projects/structure-peer-to-peer/internal/binary"
	"github.com/structure-projects/structure-peer-to-peer/internal/config"
	"github.com/structure-projects/structure-peer-to-peer/internal/daemon"
	"github.com/structure-projects/structure-peer-to-peer/internal/paths"
	"github.com/structure-projects/structure-peer-to-peer/internal/provision"
	"github.com/structure-projects/structure-peer-to-peer/internal/tsclient"
	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

type fakeSupervisor struct {
	state      daemon.State
	stateErr   error
	startState daemon.State
	startErr   error
	stopErr    error
	killErr    error
	symlinkErr error

	startOpts daemon.StartOptions
	calls     []string
}

func (f *fakeSupervisor) Start(_ context.Context, opts daemon.StartOptions) (daemon.State, error) {
	f.calls = append(f.calls, "start")
	f.startOpts = opts
	if f.startErr != nil {
		return daemon.State{}, f.startErr
	}
	f.state = f.startState
	return f.startState, nil
}

func (f *fakeSupervisor) Stop(context.Context) error {
	f.calls = append(f.calls, "stop")
	return f.stopErr
}

func (f *fakeSupervisor) State(context.Context) (daemon.State, error) {
	return f.state, f.stateErr
}

func (f *fakeSupervisor) KillAll(context.Context) error {
	f.calls = append(f.calls, "killall")
	return f.killErr
}

func (f *fakeSupervisor) EnsureLegacySymlink(context.Context) error {
	f.calls = append(f.calls, "symlink")
	return f.symlinkErr
}

type fakeResolver struct {
	found map[string]string
	err   error
}

func (f fakeResolver) Resolve(name string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	path, ok := f.found[name]
	if !ok {
		return "", binary.ErrNotFound
	}
	return path, nil
}

type fakeCLI struct {
	sup *fakeSupervisor

	status    *tsclient.Status
	statusErr error
	upErr     error
	downErr   error

	up         []tsclient.UpConfig
	socket     string
	executable string
}

func (f *fakeCLI) Up(_ context.Context, cfg tsclient.UpConfig) error {
	f.sup.calls = append(f.sup.calls, "up")
	f.up = append(f.up, cfg)
	return f.upErr
}

func (f *fakeCLI) Down(context.Context) error {
	f.sup.calls = append(f.sup.calls, "down")
	return f.downErr
}

func (f *fakeCLI) Status(context.Context) (*tsclient.Status, error) {
	return f.status, f.statusErr
}

func (f *fakeCLI) Version(context.Context) (string, error) { return "1.92.3", nil }

type harness struct {
	ctrl *Controller
	sup  *fakeSupervisor
	cli  *fakeCLI
	cfg  *config.Config
}

// testSocket is fixed so a State can be built without a *testing.T.
const testSocket = "/private/var/run/tailscale/tailscaled.sock"

// testDirs keeps the legacy symlink inside a temp dir. Pointing it at the real
// /var/run path would make Diagnose read whatever tailscaled the developer's host
// has installed, and the assertions here would depend on that.
func testDirs(t *testing.T) paths.PlatformDirs {
	t.Helper()
	return paths.PlatformDirs{
		StateDir:      "/private/var/lib/tailscale",
		StateFile:     "/private/var/lib/tailscale/tailscaled.state",
		RunDir:        "/private/var/run/tailscale",
		Socket:        testSocket,
		PidFile:       "/private/var/run/tailscale/tailscaled.pid",
		LogFile:       "/private/var/log/tailscale.log",
		LegacySymlink: filepath.Join(t.TempDir(), "legacy", "tailscaled.socket"),
	}
}

func newHarness(t *testing.T, root bool, mutate func(*harness)) *harness {
	t.Helper()

	cfg := config.Defaults()
	cfg.Tailscale.Hostname = "macbookpro"
	cfg.Provision.Manual.AuthKey = "tskey-auth-example"

	sup := &fakeSupervisor{}
	h := &harness{sup: sup, cli: &fakeCLI{sup: sup}, cfg: &cfg}
	if mutate != nil {
		mutate(h)
	}

	dirs := testDirs(t)
	provisioner, err := provision.New(h.cfg)
	require.NoError(t, err)

	ctrl, err := New(Options{
		Config:      h.cfg,
		Version:     "0.1.0-test",
		Dirs:        &dirs,
		Supervisor:  h.sup,
		Provisioner: provisioner,
		Resolver: fakeResolver{found: map[string]string{
			binary.Tailscale:  "/opt/bin/tailscale",
			binary.Tailscaled: "/opt/bin/tailscaled",
		}},
		NewTailscale: func(executable, socket string) TailscaleCLI {
			h.cli.executable, h.cli.socket = executable, socket
			return h.cli
		},
		IsRoot: func() bool { return root },
	})
	require.NoError(t, err)

	h.ctrl = ctrl
	return h
}

func readyState() daemon.State {
	return daemon.State{Running: true, PID: 4242, Socket: testSocket, SocketExists: true}
}

func TestStartRequiresRoot(t *testing.T) {
	h := newHarness(t, false, nil)

	err := h.ctrl.Start(context.Background())

	require.ErrorIs(t, err, ErrNeedsRoot)
	assert.Empty(t, h.sup.calls, "an unprivileged start must not touch the host")
}

func TestStartRunsTheFullSequence(t *testing.T) {
	h := newHarness(t, true, func(h *harness) { h.sup.startState = readyState() })

	require.NoError(t, h.ctrl.Start(context.Background()))

	assert.Equal(t, []string{"start", "symlink", "up"}, h.sup.calls)
	assert.Equal(t, "/opt/bin/tailscaled", h.sup.startOpts.Executable)
	assert.Equal(t, config.DefaultPort, h.sup.startOpts.Port)
	assert.False(t, h.sup.startOpts.Userspace, "a host with a tunnel device must get a real one")
	assert.Equal(t, testSocket, h.cli.socket, "the CLI must be bound to our socket")
	assert.Equal(t, "/opt/bin/tailscale", h.cli.executable)

	require.Len(t, h.cli.up, 1)
	up := h.cli.up[0]
	assert.Equal(t, "tskey-auth-example", up.AuthKey)
	assert.Equal(t, config.DefaultLoginServer, up.LoginServer)
	assert.Equal(t, "macbookpro", up.Hostname)
	assert.True(t, up.AcceptRoutes)
	assert.False(t, up.AcceptDNS)
	assert.True(t, up.Reset, "stale routes from a previous role must be cleared")
}

// The config knob has to reach the daemon; accepting it and ignoring it would
// leave a documented setting that silently does nothing.
func TestStartForwardsUserspaceNetworking(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.cfg.Tailscale.Userspace = true
		h.sup.startState = readyState()
	})

	require.NoError(t, h.ctrl.Start(context.Background()))

	assert.True(t, h.sup.startOpts.Userspace)
}

func TestStartAdvertisesRoutesInGatewayMode(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.cfg.Mode = config.ModeGateway
		h.cfg.Tailscale.AdvertiseRoutes = []string{"172.24.0.0/16"}
		h.sup.startState = readyState()
	})

	require.NoError(t, h.ctrl.Start(context.Background()))

	require.Len(t, h.cli.up, 1)
	assert.Equal(t, []string{"172.24.0.0/16"}, h.cli.up[0].AdvertiseRoutes)
}

// Provisioning happens before the daemon is touched: a missing key must not leave a
// daemon running with no session.
func TestStartFetchesCredentialsBeforeStartingTheDaemon(t *testing.T) {
	h := newHarness(t, true, func(h *harness) { h.cfg.Provision.Manual.AuthKey = "" })

	err := h.ctrl.Start(context.Background())

	require.ErrorIs(t, err, provision.ErrMissingAuthKey)
	assert.Empty(t, h.sup.calls)
}

func TestStartFailsWhenBinaryIsMissing(t *testing.T) {
	dirs := testDirs(t)
	cfg := config.Defaults()
	cfg.Provision.Manual.AuthKey = "tskey-auth-example"
	sup := &fakeSupervisor{}

	ctrl, err := New(Options{
		Config:     &cfg,
		Dirs:       &dirs,
		Supervisor: sup,
		Resolver:   fakeResolver{found: map[string]string{}},
		IsRoot:     func() bool { return true },
	})
	require.NoError(t, err)

	err = ctrl.Start(context.Background())
	require.ErrorIs(t, err, binary.ErrNotFound)
	assert.Equal(t, p2papi.CodeBinaryNotFound, ErrorCode(err))
	assert.Empty(t, sup.calls)
}

// The symlink exists only for third-party tooling; our own calls pass --socket, so
// failing to write it must not fail the start.
func TestStartSurvivesSymlinkFailure(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.sup.startState = readyState()
		h.sup.symlinkErr = errors.New("read-only file system")
	})

	require.NoError(t, h.ctrl.Start(context.Background()))
	assert.Equal(t, []string{"start", "symlink", "up"}, h.sup.calls)
}

func TestStartPropagatesUpFailure(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.sup.startState = readyState()
		h.cli.upErr = errors.New("backend error: invalid key")
	})

	err := h.ctrl.Start(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid key")
}

func TestStopDisconnectsThenStops(t *testing.T) {
	h := newHarness(t, true, func(h *harness) { h.sup.state = readyState() })

	require.NoError(t, h.ctrl.Stop(context.Background()))
	assert.Equal(t, []string{"down", "stop"}, h.sup.calls)
}

func TestStopSkipsDisconnectWhenTheDaemonIsDown(t *testing.T) {
	h := newHarness(t, true, func(h *harness) { h.sup.stateErr = daemon.ErrNotRunning })

	require.NoError(t, h.ctrl.Stop(context.Background()))
	assert.Equal(t, []string{"stop"}, h.sup.calls)
}

// Stopping something that is already stopped is what every wrapper script does
// twice, so it has to succeed.
func TestStopIsIdempotent(t *testing.T) {
	h := newHarness(t, true, func(h *harness) { h.sup.stopErr = daemon.ErrNotRunning })

	require.NoError(t, h.ctrl.Stop(context.Background()))
}

func TestStopStillStopsWhenDisconnectFails(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.sup.state = readyState()
		h.cli.downErr = errors.New("connection refused")
	})

	require.NoError(t, h.ctrl.Stop(context.Background()))
	assert.Equal(t, []string{"down", "stop"}, h.sup.calls)
}

func TestStopRequiresRoot(t *testing.T) {
	h := newHarness(t, false, nil)

	require.ErrorIs(t, h.ctrl.Stop(context.Background()), ErrNeedsRoot)
	assert.Empty(t, h.sup.calls)
}

// A missing tailscale binary must not turn stop into a no-op, and must not be
// silent either: the daemon goes down but the node stays registered upstream.
func TestStopStillStopsWhenTheCLICannotBeResolved(t *testing.T) {
	dirs := testDirs(t)
	cfg := config.Defaults()
	cfg.Provision.Manual.AuthKey = "tskey-auth-example"
	sup := &fakeSupervisor{state: readyState()}
	logs, observed := observer.New(zapcore.WarnLevel)

	ctrl, err := New(Options{
		Config:     &cfg,
		Dirs:       &dirs,
		Supervisor: sup,
		Resolver:   fakeResolver{found: map[string]string{}},
		Logger:     zap.New(logs),
		IsRoot:     func() bool { return true },
	})
	require.NoError(t, err)

	require.NoError(t, ctrl.Stop(context.Background()))
	assert.Equal(t, []string{"stop"}, sup.calls)
	require.Equal(t, 1, observed.Len())
	assert.Contains(t, observed.All()[0].Message, "without disconnecting")
}

func TestRestartStopsThenStarts(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.sup.state = readyState()
		h.sup.startState = readyState()
	})

	require.NoError(t, h.ctrl.Restart(context.Background()))
	assert.Equal(t, []string{"down", "stop", "start", "symlink", "up"}, h.sup.calls)
}

func TestRestartWorksFromAStoppedNode(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.sup.stateErr = daemon.ErrNotRunning
		h.sup.stopErr = daemon.ErrNotRunning
		h.sup.startState = readyState()
	})

	require.NoError(t, h.ctrl.Restart(context.Background()))
	assert.Equal(t, []string{"stop", "start", "symlink", "up"}, h.sup.calls)
}

func TestKillAllAndFixSymlinkRequireRoot(t *testing.T) {
	h := newHarness(t, false, nil)

	require.ErrorIs(t, h.ctrl.KillAll(context.Background()), ErrNeedsRoot)
	require.ErrorIs(t, h.ctrl.FixSymlink(context.Background()), ErrNeedsRoot)
}

func TestKillAllTreatsNothingRunningAsSuccess(t *testing.T) {
	h := newHarness(t, true, func(h *harness) { h.sup.killErr = daemon.ErrNotRunning })

	require.NoError(t, h.ctrl.KillAll(context.Background()))
	assert.Equal(t, []string{"killall"}, h.sup.calls)
}

// Reading status is the one thing that must work for an ordinary user.
func TestStatusWorksWithoutRoot(t *testing.T) {
	h := newHarness(t, false, func(h *harness) {
		h.sup.state = readyState()
		h.cli.status = &tsclient.Status{
			BackendState: tsclient.StateRunning,
			Version:      "1.92.3",
			Self:         tsclient.Peer{HostName: "MacBookPro", DNSName: "macbookpro.structured.internal", TailscaleIPs: []string{"100.64.0.7"}},
		}
	})

	status, err := h.ctrl.Status(context.Background())
	require.NoError(t, err)

	assert.True(t, status.Connected)
	assert.Equal(t, "100.64.0.7", status.IPv4)
	assert.Equal(t, "MacBookPro", status.Hostname)
	assert.Equal(t, 4242, status.PID)
	assert.Equal(t, "1.92.3", status.TailscaleVersion)
	assert.Equal(t, string(config.ModeClient), status.Mode)
}

// A stopped node must still report, and must not attempt to reach a socket that
// isn't there.
func TestStatusOnStoppedDaemonReportsWithoutCallingTheCLI(t *testing.T) {
	h := newHarness(t, false, func(h *harness) {
		h.sup.stateErr = daemon.ErrNotRunning
		h.cli.statusErr = errors.New("the CLI must not be called")
	})

	status, err := h.ctrl.Status(context.Background())
	require.NoError(t, err)

	assert.False(t, status.DaemonRunning)
	assert.False(t, status.Connected)
	assert.Equal(t, tsclient.StateStopped, status.BackendState)
	assert.Equal(t, testSocket, status.Socket)
}

// A live process with no socket is the wedged state; asking it for status would
// hang, so it is reported as stopped.
func TestStatusTreatsSocketlessDaemonAsUnreachable(t *testing.T) {
	h := newHarness(t, false, func(h *harness) {
		h.sup.state = daemon.State{Running: true, PID: 99}
		h.cli.statusErr = errors.New("the CLI must not be called")
	})

	status, err := h.ctrl.Status(context.Background())
	require.NoError(t, err)

	assert.True(t, status.DaemonRunning)
	assert.Equal(t, tsclient.StateStopped, status.BackendState)
}

func TestStatusOrdersPeersDeterministically(t *testing.T) {
	h := newHarness(t, false, func(h *harness) {
		h.sup.state = readyState()
		h.cli.status = &tsclient.Status{
			BackendState: tsclient.StateRunning,
			Peers: map[string]tsclient.Peer{
				"nodekey:b": {HostName: "netgateway", TailscaleIPs: []string{"fd7a:115c:a1e0::9", "100.64.0.9"}, PrimaryRoutes: []string{"172.24.0.0/16"}, Online: true},
				"nodekey:a": {HostName: "alpha", TailscaleIPs: []string{"100.64.0.3"}},
				"nodekey:c": {HostName: "zulu"},
			},
		}
	})

	status, err := h.ctrl.Status(context.Background())
	require.NoError(t, err)

	require.Len(t, status.Peers, 3)
	assert.Equal(t, []string{"alpha", "netgateway", "zulu"},
		[]string{status.Peers[0].Hostname, status.Peers[1].Hostname, status.Peers[2].Hostname})
	assert.Equal(t, "100.64.0.9", status.Peers[1].IPv4, "IPv6 must not be reported as the IPv4")
	assert.Equal(t, []string{"172.24.0.0/16"}, status.Peers[1].Routes)
}

func TestDiagnoseReportsMissingBinariesAndStoppedDaemon(t *testing.T) {
	dirs := testDirs(t)
	cfg := config.Defaults()
	cfg.Provision.Manual.AuthKey = "tskey-auth-example"

	ctrl, err := New(Options{
		Config:     &cfg,
		Version:    "0.1.0-test",
		Dirs:       &dirs,
		Supervisor: &fakeSupervisor{stateErr: daemon.ErrNotRunning},
		Resolver:   fakeResolver{found: map[string]string{}},
		IsRoot:     func() bool { return false },
	})
	require.NoError(t, err)

	diag, err := ctrl.Diagnose(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "0.1.0-test", diag.ClientVersion)
	assert.False(t, diag.Privileged)
	assert.Equal(t, "manual", diag.Provisioner)
	assert.Equal(t, dirs.Socket, diag.Paths.Socket)
	require.Len(t, diag.Binaries, 2)
	assert.False(t, diag.Binaries[0].Found)
	assert.Contains(t, diag.Problems, "tailscaled not found: run `make deps`")
	assert.Contains(t, diag.Problems, "tailscaled is not running; run `sudo stp2p start`")
}

func TestDiagnoseFlagsTheWedgedSocketlessDaemon(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		h.sup.state = daemon.State{Running: true, PID: 77}
	})

	diag, err := h.ctrl.Diagnose(context.Background())
	require.NoError(t, err)

	assert.True(t, diag.Daemon.Running)
	assert.False(t, diag.Daemon.SocketExists)
	require.NotEmpty(t, diag.Problems)
	assert.Contains(t, diag.Problems[0], "kill-all")
}

// A symlink pointing at another daemon is why a bare `tailscale status` can
// disagree with `stp2p status`, which is confusing enough to name explicitly.
func TestDiagnoseFlagsAMisdirectedLegacySymlink(t *testing.T) {
	dirs := testDirs(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(dirs.LegacySymlink), 0o755))
	require.NoError(t, os.Symlink("/var/run/tailscaled.sock", dirs.LegacySymlink))

	cfg := config.Defaults()
	cfg.Provision.Manual.AuthKey = "tskey-auth-example"
	ctrl, err := New(Options{
		Config:     &cfg,
		Dirs:       &dirs,
		Supervisor: &fakeSupervisor{state: readyState()},
		Resolver: fakeResolver{found: map[string]string{
			binary.Tailscale:  "/opt/bin/tailscale",
			binary.Tailscaled: "/opt/bin/tailscaled",
		}},
		NewTailscale: func(string, string) TailscaleCLI {
			return &fakeCLI{sup: &fakeSupervisor{}, status: &tsclient.Status{BackendState: tsclient.StateRunning}}
		},
		IsRoot: func() bool { return true },
	})
	require.NoError(t, err)

	diag, err := ctrl.Diagnose(context.Background())
	require.NoError(t, err)

	assert.False(t, diag.Daemon.LegacySymlinkOK)
	joined := strings.Join(diag.Problems, "\n")
	assert.Contains(t, joined, "fix-symlink")
	assert.Contains(t, joined, "/var/run/tailscaled.sock")
}

func TestDiagnoseIncludesStatusAndFlagsUnauthenticatedNode(t *testing.T) {
	h := newHarness(t, false, func(h *harness) {
		h.sup.state = readyState()
		h.cli.status = &tsclient.Status{BackendState: tsclient.StateNeedsLogin}
	})

	diag, err := h.ctrl.Diagnose(context.Background())
	require.NoError(t, err)

	require.NotNil(t, diag.Status)
	assert.Equal(t, tsclient.StateNeedsLogin, diag.Status.BackendState)
	assert.Contains(t, diag.Problems, "the node is not authenticated; the auth key may be expired or already used")
}

func TestDiagnoseReportsInvalidConfig(t *testing.T) {
	h := newHarness(t, true, func(h *harness) {
		// A client that advertises routes is the misconfiguration that would
		// silently make two nodes fight over a subnet.
		h.cfg.Tailscale.AdvertiseRoutes = []string{"172.24.0.0/16"}
		h.sup.state = readyState()
		h.cli.status = &tsclient.Status{BackendState: tsclient.StateRunning}
	})

	diag, err := h.ctrl.Diagnose(context.Background())
	require.NoError(t, err)

	require.NotEmpty(t, diag.Problems)
	joined := strings.Join(diag.Problems, "\n")
	assert.Contains(t, joined, "config invalid")
	assert.Contains(t, joined, "advertiseRoutes")
}

func TestErrorCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"needs root", ErrNeedsRoot, p2papi.CodeNeedsRoot},
		{"wrapped needs root", errors.Join(errors.New("start"), ErrNeedsRoot), p2papi.CodeNeedsRoot},
		{"missing key", provision.ErrMissingAuthKey, p2papi.CodeMissingAuthKey},
		{"not implemented", provision.ErrNotImplemented, p2papi.CodeNotImplemented},
		{"binary missing", binary.ErrNotFound, p2papi.CodeBinaryNotFound},
		{"not running", daemon.ErrNotRunning, p2papi.CodeNotRunning},
		{"anything else", errors.New("boom"), p2papi.CodeInternal},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ErrorCode(tc.err))
		})
	}
}

func TestNewRequiresConfig(t *testing.T) {
	_, err := New(Options{})
	require.Error(t, err)
}

func TestNewRejectsUnknownProvisioner(t *testing.T) {
	cfg := config.Defaults()
	cfg.Provisioner = "carrier-pigeon"
	dirs := testDirs(t)

	_, err := New(Options{Config: &cfg, Dirs: &dirs})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "carrier-pigeon")
}

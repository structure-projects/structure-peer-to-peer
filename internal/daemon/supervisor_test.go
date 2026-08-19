//go:build darwin || linux

package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/structure-projects/structure-peer-to-peer/internal/paths"
)

// fakeRunner stands in for real processes: the supervisor's own filesystem work
// still happens for real, inside a temp dir.
type fakeRunner struct {
	nextPID int
	started []Command
	// onStart runs after the launch is recorded, letting a test decide whether
	// the process stays alive and whether the socket ever shows up.
	onStart  func(f *fakeRunner, pid int, cmd Command) error
	alive    map[int]bool
	dieOn    map[syscall.Signal]bool
	signals  []signalRecord
	findPIDs []int
	findErr  error
}

type signalRecord struct {
	pid int
	sig syscall.Signal
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		nextPID: 4242,
		alive:   map[int]bool{},
		dieOn:   map[syscall.Signal]bool{syscall.SIGTERM: true, syscall.SIGKILL: true},
	}
}

func (f *fakeRunner) Start(_ context.Context, cmd Command) (int, error) {
	f.started = append(f.started, cmd)
	pid := f.nextPID
	f.nextPID++

	if f.onStart == nil {
		f.alive[pid] = true
		return pid, nil
	}
	if err := f.onStart(f, pid, cmd); err != nil {
		return 0, err
	}
	return pid, nil
}

func (f *fakeRunner) Alive(pid int) bool { return f.alive[pid] }

func (f *fakeRunner) Signal(pid int, sig syscall.Signal) error {
	f.signals = append(f.signals, signalRecord{pid: pid, sig: sig})
	if !f.alive[pid] {
		return ErrNotRunning
	}
	if f.dieOn[sig] {
		delete(f.alive, pid)
	}
	return nil
}

func (f *fakeRunner) Find(context.Context, string) ([]int, error) {
	return f.findPIDs, f.findErr
}

func (f *fakeRunner) sentSignals() []syscall.Signal {
	var out []syscall.Signal
	for _, s := range f.signals {
		out = append(out, s.sig)
	}
	return out
}

func newTestSupervisor(t *testing.T) (*unixSupervisor, *fakeRunner) {
	t.Helper()

	base := t.TempDir()
	dirs := paths.PlatformDirs{
		StateDir:      filepath.Join(base, "state"),
		StateFile:     filepath.Join(base, "state", "tailscaled.state"),
		RunDir:        filepath.Join(base, "run"),
		Socket:        filepath.Join(base, "run", "tailscaled.sock"),
		PidFile:       filepath.Join(base, "run", "tailscaled.pid"),
		LogFile:       filepath.Join(base, "log", "tailscale.log"),
		LegacySymlink: filepath.Join(base, "legacy", "tailscaled.socket"),
	}

	runner := newFakeRunner()
	s := NewSupervisor(dirs, runner, nil).(*unixSupervisor)
	// Keep the polling loops fast; the real values would make tests crawl.
	s.pollInterval = time.Millisecond
	s.stopGrace = 20 * time.Millisecond
	s.killGrace = 20 * time.Millisecond

	return s, runner
}

// healthyStart makes the fake behave like a working tailscaled: alive, listening.
func healthyStart(socket string) func(*fakeRunner, int, Command) error {
	return func(f *fakeRunner, pid int, _ Command) error {
		f.alive[pid] = true
		return os.WriteFile(socket, nil, 0o600)
	}
}

// aliveButDeaf is a process that starts and stays up but never binds its socket.
func aliveButDeaf(f *fakeRunner, pid int, _ Command) error {
	f.alive[pid] = true
	return nil
}

func TestStartWaitsForProcessAndSocket(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = healthyStart(s.dirs.Socket)

	state, err := s.Start(context.Background(), StartOptions{Executable: "/opt/tailscaled", Port: 41641})
	require.NoError(t, err)

	assert.True(t, state.Ready())
	assert.Equal(t, 4242, state.PID)
	assert.Equal(t, s.dirs.Socket, state.Socket)

	require.Len(t, runner.started, 1)
	cmd := runner.started[0]
	assert.Equal(t, "/opt/tailscaled", cmd.Path)
	assert.Equal(t, []string{
		"--state=" + s.dirs.StateFile,
		"--socket=" + s.dirs.Socket,
		"--port=41641",
	}, cmd.Args)
	assert.Equal(t, s.dirs.LogFile, cmd.LogFile)

	pid, err := os.ReadFile(s.dirs.PidFile)
	require.NoError(t, err)
	assert.Equal(t, "4242", strings.TrimSpace(string(pid)))
}

// Userspace networking is the only way to run where no tunnel device can be
// created, so the flag must reach tailscaled rather than stay a config knob.
func TestStartPassesUserspaceNetworking(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = healthyStart(s.dirs.Socket)

	_, err := s.Start(context.Background(), StartOptions{
		Executable: "/opt/tailscaled",
		Port:       41641,
		Userspace:  true,
	})
	require.NoError(t, err)

	require.Len(t, runner.started, 1)
	assert.Equal(t, []string{
		"--state=" + s.dirs.StateFile,
		"--socket=" + s.dirs.Socket,
		"--port=41641",
		"--tun=userspace-networking",
	}, runner.started[0].Args)
}

func TestStartRequiresExecutable(t *testing.T) {
	s, _ := newTestSupervisor(t)

	_, err := s.Start(context.Background(), StartOptions{Port: 41641})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "executable is required")
}

func TestStartFailsWhenProcessExitsImmediately(t *testing.T) {
	s, runner := newTestSupervisor(t)
	// Never marks the pid alive: this is tailscaled dying on a bad flag.
	runner.onStart = func(*fakeRunner, int, Command) error { return nil }

	_, err := s.Start(context.Background(), StartOptions{Executable: "/opt/tailscaled", Port: 41641})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exited during startup")
	assert.Contains(t, err.Error(), s.dirs.LogFile)
}

func TestStartFailsWhenSocketNeverAppears(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = aliveButDeaf

	_, err := s.Start(context.Background(), StartOptions{
		Executable:   "/opt/tailscaled",
		Port:         41641,
		ReadyTimeout: 20 * time.Millisecond,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not appear")

	// A daemon that is up but not listening would keep the pid file and block the
	// next start, so a failed start has to take its own process back down.
	assert.Equal(t, []signalRecord{{pid: 4242, sig: syscall.SIGTERM}}, runner.signals)
	assert.False(t, runner.alive[4242])
	assert.NoFileExists(t, s.dirs.PidFile)
}

func TestStartRollsBackOnContextCancellation(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = aliveButDeaf

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(5 * time.Millisecond)
		cancel()
	}()

	_, err := s.Start(ctx, StartOptions{
		Executable:   "/opt/tailscaled",
		Port:         41641,
		ReadyTimeout: 2 * time.Second,
	})
	require.ErrorIs(t, err, context.Canceled)

	// Rollback must not inherit the cancelled context, or SIGTERM would be given
	// no grace period at all before escalating.
	assert.Equal(t, []signalRecord{{pid: 4242, sig: syscall.SIGTERM}}, runner.signals)
	assert.False(t, runner.alive[4242])
}

func TestStartRollsBackWhenPidFileCannotBeWritten(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = healthyStart(s.dirs.Socket)
	// A directory where the pid file belongs makes the write fail without any
	// dependency on the current user's privileges.
	require.NoError(t, os.MkdirAll(s.dirs.PidFile, 0o755))

	_, err := s.Start(context.Background(), StartOptions{Executable: "/opt/tailscaled", Port: 41641})
	require.Error(t, err)
	assert.Contains(t, err.Error(), s.dirs.PidFile)

	assert.Equal(t, []signalRecord{{pid: 4242, sig: syscall.SIGTERM}}, runner.signals)
	assert.NoFileExists(t, s.dirs.Socket)
}

// The rollback path also runs when the daemon is already gone; it must not turn a
// clear startup error into a confusing teardown error.
func TestStartRollbackToleratesAlreadyDeadProcess(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = func(*fakeRunner, int, Command) error { return nil }

	_, err := s.Start(context.Background(), StartOptions{Executable: "/opt/tailscaled", Port: 41641})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exited during startup")
}

func TestStartToleratesSocketAppearingLate(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.onStart = aliveButDeaf
	// The socket shows up only after a few poll iterations.
	go func() {
		time.Sleep(5 * time.Millisecond)
		_ = os.WriteFile(s.dirs.Socket, nil, 0o600)
	}()

	state, err := s.Start(context.Background(), StartOptions{
		Executable:   "/opt/tailscaled",
		Port:         41641,
		ReadyTimeout: 2 * time.Second,
	})
	require.NoError(t, err)
	assert.True(t, state.Ready())
}

func TestStartIsNoOpWhenAlreadyReady(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.Socket, nil, 0o600))
	require.NoError(t, os.WriteFile(s.dirs.PidFile, []byte("777\n"), 0o644))
	runner.alive[777] = true

	state, err := s.Start(context.Background(), StartOptions{Executable: "/opt/tailscaled", Port: 41641})
	require.NoError(t, err)

	assert.Equal(t, 777, state.PID)
	assert.Empty(t, runner.started, "must not launch a second daemon")
}

// A socket left behind by an unclean shutdown blocks tailscaled from binding, so
// start has to clear it first.
func TestStartRemovesStaleSocket(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.Socket, []byte("stale"), 0o600))

	sawStaleSocket := true
	runner.onStart = func(f *fakeRunner, pid int, cmd Command) error {
		_, err := os.Stat(s.dirs.Socket)
		sawStaleSocket = err == nil
		return healthyStart(s.dirs.Socket)(f, pid, cmd)
	}

	_, err := s.Start(context.Background(), StartOptions{Executable: "/opt/tailscaled", Port: 41641})
	require.NoError(t, err)
	assert.False(t, sawStaleSocket, "stale socket must be gone before tailscaled starts")
}

func TestStopSignalsThenCleansUp(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.Socket, nil, 0o600))
	require.NoError(t, os.WriteFile(s.dirs.PidFile, []byte("555"), 0o644))
	runner.alive[555] = true

	require.NoError(t, s.Stop(context.Background()))

	assert.Equal(t, []syscall.Signal{syscall.SIGTERM}, runner.sentSignals())
	assert.NoFileExists(t, s.dirs.Socket)
	assert.NoFileExists(t, s.dirs.PidFile)
}

func TestStopEscalatesToSIGKILL(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.PidFile, []byte("555"), 0o644))
	runner.alive[555] = true
	runner.dieOn = map[syscall.Signal]bool{syscall.SIGKILL: true}

	require.NoError(t, s.Stop(context.Background()))
	assert.Equal(t, []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}, runner.sentSignals())
}

func TestStopFailsWhenProcessSurvivesSIGKILL(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.PidFile, []byte("555"), 0o644))
	runner.alive[555] = true
	runner.dieOn = map[syscall.Signal]bool{}

	err := s.Stop(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "survived SIGKILL")
}

func TestStopIsIdempotent(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.Socket, nil, 0o600))

	require.NoError(t, s.Stop(context.Background()))
	require.NoError(t, s.Stop(context.Background()))

	assert.Empty(t, runner.signals, "nothing to signal when nothing is running")
	assert.NoFileExists(t, s.dirs.Socket, "a stale socket is removed even when not running")
}

func TestStateReportsSocketWithoutProcess(t *testing.T) {
	s, _ := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.Socket, nil, 0o600))

	state, err := s.State(context.Background())
	require.NoError(t, err)

	assert.False(t, state.Running)
	assert.True(t, state.SocketExists)
	assert.False(t, state.Ready())
}

// A daemon started by the reference shell script leaves no pid file we own, so
// status has to fall back to process discovery.
func TestStateFallsBackToProcessDiscovery(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.findPIDs = []int{9001}

	state, err := s.State(context.Background())
	require.NoError(t, err)

	assert.True(t, state.Running)
	assert.Equal(t, 9001, state.PID)
}

func TestStateIgnoresCorruptPidFile(t *testing.T) {
	s, _ := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.PidFile, []byte("not-a-pid"), 0o644))

	state, err := s.State(context.Background())
	require.NoError(t, err)
	assert.False(t, state.Running)
}

func TestStatePropagatesDiscoveryError(t *testing.T) {
	s, runner := newTestSupervisor(t)
	runner.findErr = errors.New("pgrep exploded")

	_, err := s.State(context.Background())
	require.Error(t, err)
}

func TestKillAllTerminatesEveryDaemon(t *testing.T) {
	s, runner := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.Socket, nil, 0o600))
	runner.findPIDs = []int{101, 102}
	runner.alive[101] = true
	runner.alive[102] = true

	require.NoError(t, s.KillAll(context.Background()))

	assert.Equal(t, []signalRecord{
		{pid: 101, sig: syscall.SIGTERM},
		{pid: 102, sig: syscall.SIGTERM},
	}, runner.signals)
	assert.NoFileExists(t, s.dirs.Socket)
}

func TestEnsureLegacySymlinkCreatesLink(t *testing.T) {
	s, _ := newTestSupervisor(t)

	require.NoError(t, s.EnsureLegacySymlink(context.Background()))

	target, err := os.Readlink(s.dirs.LegacySymlink)
	require.NoError(t, err)
	assert.Equal(t, s.dirs.Socket, target)
}

func TestEnsureLegacySymlinkRepairsWrongTarget(t *testing.T) {
	s, _ := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(s.dirs.LegacySymlink), 0o755))
	require.NoError(t, os.Symlink("/somewhere/else.sock", s.dirs.LegacySymlink))

	require.NoError(t, s.EnsureLegacySymlink(context.Background()))

	target, err := os.Readlink(s.dirs.LegacySymlink)
	require.NoError(t, err)
	assert.Equal(t, s.dirs.Socket, target)
}

// The well-known path is where a system-installed tailscaled puts its own live
// socket, and we run as root; removing it would cut that daemon off from its
// clients, so a non-symlink is left alone.
func TestEnsureLegacySymlinkRefusesToReplaceNonSymlink(t *testing.T) {
	s, _ := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(s.dirs.LegacySymlink), 0o755))
	require.NoError(t, os.WriteFile(s.dirs.LegacySymlink, []byte("someone else's socket"), 0o600))

	err := s.EnsureLegacySymlink(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a symlink")
	assert.Equal(t, "someone else's socket", readFile(t, s.dirs.LegacySymlink))
}

func TestEnsureLegacySymlinkIsIdempotent(t *testing.T) {
	s, _ := newTestSupervisor(t)

	require.NoError(t, s.EnsureLegacySymlink(context.Background()))
	require.NoError(t, s.EnsureLegacySymlink(context.Background()))
}

func TestWritePIDRoundTrips(t *testing.T) {
	s, _ := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))

	require.NoError(t, s.writePID(31337))
	pid, err := s.readPID()
	require.NoError(t, err)
	assert.Equal(t, 31337, pid)
	assert.Equal(t, "31337", strings.TrimSpace(readFile(t, s.dirs.PidFile)))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestReadPIDRejectsNonPositive(t *testing.T) {
	s, _ := newTestSupervisor(t)
	require.NoError(t, os.MkdirAll(s.dirs.RunDir, 0o755))
	require.NoError(t, os.WriteFile(s.dirs.PidFile, []byte(strconv.Itoa(0)), 0o644))

	pid, err := s.readPID()
	require.NoError(t, err)
	assert.Zero(t, pid)
}

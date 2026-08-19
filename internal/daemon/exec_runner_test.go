//go:build darwin || linux

package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These exercise the OS boundary the fakes in supervisor_test.go stand in for, so
// they use a real (short-lived, harmless) process rather than tailscaled.
func startSleeper(t *testing.T) (Runner, int, string) {
	t.Helper()

	runner := NewExecRunner()
	logFile := filepath.Join(t.TempDir(), "nested", "sleeper.log")

	pid, err := runner.Start(context.Background(), Command{
		Path:    "/bin/sleep",
		Args:    []string{"30"},
		LogFile: logFile,
	})
	require.NoError(t, err)
	require.Positive(t, pid)

	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})
	return runner, pid, logFile
}

func TestExecRunnerStartDetachesAndLogs(t *testing.T) {
	runner, pid, logFile := startSleeper(t)

	// Start must create the log directory, not fail because it is missing.
	_, err := os.Stat(logFile)
	assert.NoError(t, err)

	assert.True(t, runner.Alive(pid))

	// Setsid means the child leads its own session, which is what lets the daemon
	// outlive this process.
	sid, err := syscall.Getsid(pid)
	require.NoError(t, err)
	assert.Equal(t, pid, sid)
}

func TestExecRunnerStartRejectsMissingBinary(t *testing.T) {
	runner := NewExecRunner()
	_, err := runner.Start(context.Background(), Command{
		Path:    filepath.Join(t.TempDir(), "does-not-exist"),
		LogFile: filepath.Join(t.TempDir(), "x.log"),
	})
	assert.Error(t, err)
}

func TestExecRunnerAliveRejectsNonPositivePIDs(t *testing.T) {
	runner := NewExecRunner()
	assert.False(t, runner.Alive(0))
	assert.False(t, runner.Alive(-1))
	// pid 1 always exists and is not ours; EPERM must still count as alive.
	assert.True(t, runner.Alive(1))
}

func TestExecRunnerSignalTerminates(t *testing.T) {
	runner, pid, _ := startSleeper(t)

	require.NoError(t, runner.Signal(pid, syscall.SIGTERM))

	// Alive() is deliberately not asserted to flip here: the child exits but stays a
	// zombie of this test process until reaped, and kill(pid, 0) succeeds for
	// zombies. See the Release comment in exec_runner.go — in production the starting
	// process has already exited, so init reaps and this cannot happen.
}

// A stale pid file points at a process that no longer exists; the supervisor relies
// on that presenting as ErrNotRunning rather than a generic failure.
func TestExecRunnerSignalReportsExitedProcess(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "0.01")
	require.NoError(t, cmd.Start())
	pid := cmd.Process.Pid
	require.NoError(t, cmd.Wait()) // waited, therefore reaped, therefore truly gone

	runner := NewExecRunner()
	assert.ErrorIs(t, runner.Signal(pid, syscall.SIGTERM), ErrNotRunning)
	assert.False(t, runner.Alive(pid))
}

func TestExecRunnerSignalRefusesNonPositivePIDs(t *testing.T) {
	runner := NewExecRunner()
	err := runner.Signal(0, syscall.SIGTERM)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNotRunning, "pid 0 would signal the whole process group")
	assert.Error(t, runner.Signal(-1, syscall.SIGTERM))
}

func TestExecRunnerFind(t *testing.T) {
	_, pid, _ := startSleeper(t)
	runner := NewExecRunner()

	pids, err := runner.Find(context.Background(), "sleep")
	require.NoError(t, err)
	assert.Contains(t, pids, pid)
}

func TestExecRunnerFindNoMatchIsNotAnError(t *testing.T) {
	runner := NewExecRunner()
	pids, err := runner.Find(context.Background(), "stp2p-no-such-process")
	require.NoError(t, err)
	assert.Empty(t, pids)
}

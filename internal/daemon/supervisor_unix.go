//go:build darwin || linux

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/structure-projects/structure-peer-to-peer/internal/paths"
)

const (
	defaultPollInterval = 200 * time.Millisecond
	defaultStopGrace    = 5 * time.Second
	defaultKillGrace    = 2 * time.Second
)

// unixSupervisor implements Supervisor on darwin and linux.
type unixSupervisor struct {
	dirs   paths.PlatformDirs
	runner Runner
	log    *zap.Logger

	pollInterval time.Duration
	stopGrace    time.Duration
	killGrace    time.Duration
}

// NewSupervisor returns a Supervisor for the given resolved paths.
func NewSupervisor(dirs paths.PlatformDirs, runner Runner, log *zap.Logger) Supervisor {
	if log == nil {
		log = zap.NewNop()
	}
	return &unixSupervisor{
		dirs:         dirs,
		runner:       runner,
		log:          log,
		pollInterval: defaultPollInterval,
		stopGrace:    defaultStopGrace,
		killGrace:    defaultKillGrace,
	}
}

func (s *unixSupervisor) Start(ctx context.Context, opts StartOptions) (State, error) {
	if opts.Executable == "" {
		return State{}, errors.New("daemon: start: executable is required")
	}

	if current, err := s.State(ctx); err == nil && current.Ready() {
		s.log.Info("tailscaled already running", zap.Int("pid", current.PID))
		return current, nil
	}

	if err := s.prepare(); err != nil {
		return State{}, err
	}

	args := []string{
		"--state=" + s.dirs.StateFile,
		"--socket=" + s.dirs.Socket,
		"--port=" + strconv.Itoa(opts.Port),
	}
	if opts.Userspace {
		args = append(args, "--tun=userspace-networking")
	}
	s.log.Info("starting tailscaled",
		zap.String("executable", opts.Executable),
		zap.Strings("args", args))

	pid, err := s.runner.Start(ctx, Command{
		Path:    opts.Executable,
		Args:    args,
		LogFile: s.dirs.LogFile,
	})
	if err != nil {
		return State{}, err
	}

	if err := s.writePID(pid); err != nil {
		return State{}, s.rollback(pid, err)
	}

	timeout := opts.ReadyTimeout
	if timeout <= 0 {
		timeout = DefaultReadyTimeout
	}
	if err := s.waitReady(ctx, pid, timeout); err != nil {
		return State{}, s.rollback(pid, err)
	}

	s.log.Info("tailscaled ready", zap.Int("pid", pid), zap.String("socket", s.dirs.Socket))
	return State{Running: true, PID: pid, Socket: s.dirs.Socket, SocketExists: true}, nil
}

// rollback kills a daemon we just spawned but could not hand over, so a failed
// start never leaves an unsupervised tailscaled holding the socket. Only reachable
// after the "already running" early return above, so the pid is always one we
// started — never a pre-existing healthy daemon. The original error wins;
// teardown failures are logged, since reporting them instead would hide the cause.
func (s *unixSupervisor) rollback(pid int, cause error) error {
	// Detached from ctx: cancellation is one of the reasons we are here, and a
	// cancelled context would make waitExit give up instantly and escalate to
	// SIGKILL without giving tailscaled its chance to unwind routes and DNS.
	ctx := context.WithoutCancel(context.Background())

	s.log.Warn("start failed; stopping the daemon we spawned",
		zap.Int("pid", pid), zap.Error(cause))
	if err := s.terminate(ctx, pid); err != nil {
		s.log.Error("could not stop the daemon after a failed start",
			zap.Int("pid", pid), zap.Error(err))
	}
	if err := s.cleanup(); err != nil {
		s.log.Error("could not clean up after a failed start", zap.Error(err))
	}
	return cause
}

// prepare creates the directories tailscaled needs and clears a stale socket.
// A leftover socket from an unclean shutdown makes the next start fail, which is
// why the reference implementation needed a separate kill-all command.
func (s *unixSupervisor) prepare() error {
	for _, dir := range []string{
		filepath.Dir(s.dirs.StateFile),
		s.dirs.RunDir,
		filepath.Dir(s.dirs.LogFile),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("daemon: create %s: %w", dir, err)
		}
	}

	if err := os.Remove(s.dirs.Socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("daemon: remove stale socket %s: %w", s.dirs.Socket, err)
	}
	return nil
}

// waitReady polls for the process and the socket together. Either one alone is
// not enough: tailscaled can exit immediately on a bad flag, and it can be alive
// but not yet listening.
func (s *unixSupervisor) waitReady(ctx context.Context, pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		alive := s.runner.Alive(pid)
		if !alive {
			return fmt.Errorf("daemon: tailscaled exited during startup; see %s", s.dirs.LogFile)
		}
		if s.socketExists() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("daemon: socket %s did not appear within %s; see %s",
				s.dirs.Socket, timeout, s.dirs.LogFile)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.pollInterval):
		}
	}
}

func (s *unixSupervisor) Stop(ctx context.Context) error {
	state, err := s.State(ctx)
	if err != nil {
		return err
	}

	if !state.Running {
		s.log.Info("tailscaled not running; cleaning up leftovers")
		return s.cleanup()
	}

	if err := s.terminate(ctx, state.PID); err != nil {
		return err
	}
	return s.cleanup()
}

// terminate escalates SIGTERM to SIGKILL rather than starting with SIGKILL, so
// tailscaled gets the chance to tear down routes and DNS settings.
func (s *unixSupervisor) terminate(ctx context.Context, pid int) error {
	s.log.Info("stopping tailscaled", zap.Int("pid", pid))

	if err := s.runner.Signal(pid, syscall.SIGTERM); err != nil && !errors.Is(err, ErrNotRunning) {
		return err
	}
	if s.waitExit(ctx, pid, s.stopGrace) {
		return nil
	}

	s.log.Warn("tailscaled ignored SIGTERM; sending SIGKILL", zap.Int("pid", pid))
	if err := s.runner.Signal(pid, syscall.SIGKILL); err != nil && !errors.Is(err, ErrNotRunning) {
		return err
	}
	if s.waitExit(ctx, pid, s.killGrace) {
		return nil
	}
	return fmt.Errorf("daemon: pid %d survived SIGKILL", pid)
}

func (s *unixSupervisor) waitExit(ctx context.Context, pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)

	for {
		if !s.runner.Alive(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}

		select {
		case <-ctx.Done():
			return false
		case <-time.After(s.pollInterval):
		}
	}
}

func (s *unixSupervisor) State(ctx context.Context) (State, error) {
	state := State{Socket: s.dirs.Socket, SocketExists: s.socketExists()}

	pid, err := s.readPID()
	if err != nil {
		return State{}, err
	}
	if pid > 0 && s.runner.Alive(pid) {
		state.Running = true
		state.PID = pid
		return state, nil
	}

	// No usable pid file: the daemon may still have been started by something
	// else, e.g. the reference shell script or a system package.
	pids, err := s.runner.Find(ctx, "tailscaled")
	if err != nil {
		return State{}, err
	}
	if len(pids) > 0 {
		state.Running = true
		state.PID = pids[0]
	}
	return state, nil
}

func (s *unixSupervisor) KillAll(ctx context.Context) error {
	pids, err := s.runner.Find(ctx, "tailscaled")
	if err != nil {
		return err
	}

	var errs []error
	for _, pid := range pids {
		if err := s.terminate(ctx, pid); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, s.cleanup())
	return errors.Join(errs...)
}

// EnsureLegacySymlink keeps /var/run/tailscaled.socket pointing at our socket so
// a tailscale CLI invoked without --socket still reaches our daemon.
func (s *unixSupervisor) EnsureLegacySymlink(_ context.Context) error {
	link := s.dirs.LegacySymlink
	if link == "" || link == s.dirs.Socket {
		return nil
	}

	info, err := os.Lstat(link)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("daemon: inspect %s: %w", link, err)
	case info.Mode()&os.ModeSymlink != 0:
		if target, err := os.Readlink(link); err == nil && target == s.dirs.Socket {
			return nil
		}
	default:
		// Anything that is not a symlink at the well-known path is almost certainly
		// a system-installed tailscaled's live socket. Deleting it would cut that
		// daemon off from its own clients, and we run as root here, so refuse.
		return fmt.Errorf("daemon: %s exists and is not a symlink (mode %s); "+
			"another tailscaled probably owns it, so it will not be replaced", link, info.Mode())
	}

	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return fmt.Errorf("daemon: create %s: %w", filepath.Dir(link), err)
	}
	if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("daemon: remove %s: %w", link, err)
	}
	if err := os.Symlink(s.dirs.Socket, link); err != nil {
		return fmt.Errorf("daemon: link %s -> %s: %w", link, s.dirs.Socket, err)
	}

	s.log.Info("legacy socket symlink repaired",
		zap.String("link", link), zap.String("target", s.dirs.Socket))
	return nil
}

// cleanup removes the socket and pid file. Both are safe to delete once the
// process is gone, and leaving either behind breaks the next start.
func (s *unixSupervisor) cleanup() error {
	var errs []error
	for _, p := range []string{s.dirs.Socket, s.dirs.PidFile} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("daemon: remove %s: %w", p, err))
		}
	}
	return errors.Join(errs...)
}

func (s *unixSupervisor) socketExists() bool {
	_, err := os.Stat(s.dirs.Socket)
	return err == nil
}

func (s *unixSupervisor) writePID(pid int) error {
	data := []byte(strconv.Itoa(pid) + "\n")
	if err := os.WriteFile(s.dirs.PidFile, data, 0o644); err != nil {
		return fmt.Errorf("daemon: write %s: %w", s.dirs.PidFile, err)
	}
	return nil
}

// readPID returns 0 when the pid file is absent or unreadable garbage; a corrupt
// pid file must not block start or stop.
func (s *unixSupervisor) readPID() (int, error) {
	data, err := os.ReadFile(s.dirs.PidFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, fmt.Errorf("daemon: read %s: %w", s.dirs.PidFile, err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		s.log.Warn("ignoring unreadable pid file", zap.String("path", s.dirs.PidFile))
		return 0, nil
	}
	return pid, nil
}

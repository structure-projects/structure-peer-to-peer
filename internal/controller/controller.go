package controller

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"

	"go.uber.org/zap"

	"github.com/structure-projects/structure-peer-to-peer/internal/binary"
	"github.com/structure-projects/structure-peer-to-peer/internal/config"
	"github.com/structure-projects/structure-peer-to-peer/internal/daemon"
	"github.com/structure-projects/structure-peer-to-peer/internal/paths"
	"github.com/structure-projects/structure-peer-to-peer/internal/provision"
	"github.com/structure-projects/structure-peer-to-peer/internal/tsclient"
	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

// ErrNeedsRoot is returned by the mutating operations when the process is not
// privileged. Read-only operations never return it: refusing to report status
// without root would make the tool useless for the common case.
var ErrNeedsRoot = errors.New("this command must run as root")

// Options configures a Controller. Only Config and Version are required; the
// remaining fields exist so tests can substitute fakes for the host.
type Options struct {
	Config  *config.Config
	Version string
	Logger  *zap.Logger

	Dirs         *paths.PlatformDirs
	Resolver     binary.Resolver
	Supervisor   daemon.Supervisor
	Provisioner  provision.Provisioner
	NewTailscale func(executable, socket string) TailscaleCLI
	IsRoot       func() bool
}

// The in-process implementation of the published contract. Phase 2 adds a second
// implementation over a unix socket; this assertion keeps them interchangeable.
var _ p2papi.Service = (*Controller)(nil)

// Controller implements p2papi.Service in-process.
type Controller struct {
	cfg     *config.Config
	version string
	log     *zap.Logger

	dirs        paths.PlatformDirs
	resolver    binary.Resolver
	supervisor  daemon.Supervisor
	provisioner provision.Provisioner

	newTailscale func(executable, socket string) TailscaleCLI
	isRoot       func() bool
}

func New(opts Options) (*Controller, error) {
	if opts.Config == nil {
		return nil, errors.New("controller: config is required")
	}

	log := opts.Logger
	if log == nil {
		log = zap.NewNop()
	}

	dirs, err := resolveDirs(opts)
	if err != nil {
		return nil, err
	}

	provisioner := opts.Provisioner
	if provisioner == nil {
		if provisioner, err = provision.New(opts.Config); err != nil {
			return nil, err
		}
	}

	resolver := opts.Resolver
	if resolver == nil {
		resolver = binary.NewAlongside()
	}

	supervisor := opts.Supervisor
	if supervisor == nil {
		supervisor = daemon.NewSupervisor(dirs, daemon.NewExecRunner(), log.Named("daemon"))
	}

	newTailscale := opts.NewTailscale
	if newTailscale == nil {
		newTailscale = func(executable, socket string) TailscaleCLI {
			return tsclient.New(executable, socket, log.Named("tailscale"))
		}
	}

	isRoot := opts.IsRoot
	if isRoot == nil {
		isRoot = func() bool { return os.Geteuid() == 0 }
	}

	return &Controller{
		cfg:          opts.Config,
		version:      opts.Version,
		log:          log,
		dirs:         dirs,
		resolver:     resolver,
		supervisor:   supervisor,
		provisioner:  provisioner,
		newTailscale: newTailscale,
		isRoot:       isRoot,
	}, nil
}

func resolveDirs(opts Options) (paths.PlatformDirs, error) {
	if opts.Dirs != nil {
		return *opts.Dirs, nil
	}
	return paths.Resolve(paths.Overrides{
		StateDir: opts.Config.Paths.StateDir,
		RunDir:   opts.Config.Paths.RunDir,
		LogFile:  opts.Config.Paths.LogFile,
	})
}

// Dirs exposes the resolved platform paths so the CLI can report them without
// re-deriving them and risking a different answer.
func (c *Controller) Dirs() paths.PlatformDirs { return c.dirs }

// Start brings the node up. It is idempotent: on an already-running node the
// daemon is left alone and `tailscale up` re-applies the configuration, which is
// how a client is switched to gateway mode without a restart.
func (c *Controller) Start(ctx context.Context) error {
	if err := c.requireRoot(); err != nil {
		return err
	}

	tailscaled, err := c.resolver.Resolve(binary.Tailscaled)
	if err != nil {
		return err
	}
	cli, err := c.tailscale()
	if err != nil {
		return err
	}

	// Resolved before starting the daemon: a missing key should fail fast rather
	// than leave a daemon running with no session.
	node, err := c.provisioner.Fetch(ctx)
	if err != nil {
		return err
	}

	state, err := c.supervisor.Start(ctx, daemon.StartOptions{
		Executable: tailscaled,
		Port:       c.cfg.Tailscale.Port,
		Userspace:  c.cfg.Tailscale.Userspace,
	})
	if err != nil {
		return err
	}
	c.log.Info("daemon ready", zap.Int("pid", state.PID), zap.String("socket", state.Socket))

	// Only for third-party tooling that runs bare `tailscale`; our own calls always
	// pass --socket, so a failure here must not abort the start.
	if err := c.supervisor.EnsureLegacySymlink(ctx); err != nil {
		c.log.Warn("legacy socket symlink not updated", zap.Error(err))
	}

	if err := cli.Up(ctx, upConfig(node)); err != nil {
		return err
	}

	c.log.Info("node connected",
		zap.String("provisioner", c.provisioner.Name()),
		zap.String("hostname", node.Hostname),
		zap.String("loginServer", node.LoginServer))
	return nil
}

// Stop disconnects and stops the daemon. Stopping a stopped node is not an error.
func (c *Controller) Stop(ctx context.Context) error {
	if err := c.requireRoot(); err != nil {
		return err
	}

	state, err := c.supervisor.State(ctx)
	if err != nil && !errors.Is(err, daemon.ErrNotRunning) {
		return err
	}

	// Disconnect first so the control plane sees a clean departure; if that fails
	// the daemon still has to be stopped, so this is best-effort.
	if state.Ready() {
		cli, cliErr := c.tailscale()
		if cliErr != nil {
			// Reported rather than swallowed: the node stops either way, but it stays
			// registered on the control plane, and that is worth knowing.
			c.log.Warn("tailscale CLI unavailable, stopping the daemon without disconnecting",
				zap.Error(cliErr))
		} else if downErr := cli.Down(ctx); downErr != nil {
			c.log.Warn("tailscale down failed, stopping the daemon anyway", zap.Error(downErr))
		}
	}

	if err := c.supervisor.Stop(ctx); err != nil && !errors.Is(err, daemon.ErrNotRunning) {
		return err
	}
	return nil
}

func (c *Controller) Restart(ctx context.Context) error {
	if err := c.Stop(ctx); err != nil {
		return err
	}
	return c.Start(ctx)
}

// KillAll is the recovery path for a wedged host.
func (c *Controller) KillAll(ctx context.Context) error {
	if err := c.requireRoot(); err != nil {
		return err
	}
	if err := c.supervisor.KillAll(ctx); err != nil && !errors.Is(err, daemon.ErrNotRunning) {
		return err
	}
	return nil
}

// FixSymlink repairs the well-known socket path.
func (c *Controller) FixSymlink(ctx context.Context) error {
	if err := c.requireRoot(); err != nil {
		return err
	}
	return c.supervisor.EnsureLegacySymlink(ctx)
}

// Status never requires privileges.
func (c *Controller) Status(ctx context.Context) (*p2papi.Status, error) {
	state, err := c.supervisor.State(ctx)
	if err != nil && !errors.Is(err, daemon.ErrNotRunning) {
		return nil, err
	}

	status := &p2papi.Status{
		Mode:          string(c.cfg.Mode),
		LoginServer:   c.cfg.Tailscale.LoginServer,
		DaemonRunning: state.Running,
		PID:           state.PID,
		Socket:        c.dirs.Socket,
		BackendState:  tsclient.StateStopped,
		Hostname:      c.cfg.Tailscale.Hostname,
	}

	// Without a socket there is nobody to ask, and that is a normal state rather
	// than an error: a stopped node must still be reportable.
	if !state.Ready() {
		return status, nil
	}

	cli, err := c.tailscale()
	if err != nil {
		return nil, err
	}
	ts, err := cli.Status(ctx)
	if err != nil {
		return nil, err
	}

	applyTailscaleStatus(status, ts)
	return status, nil
}

// Diagnose answers "why is this not working" without needing shell access to the
// host, and without privileges.
func (c *Controller) Diagnose(ctx context.Context) (*p2papi.Diagnostics, error) {
	diag := &p2papi.Diagnostics{
		ClientVersion: c.version,
		Platform:      runtime.GOOS + "/" + runtime.GOARCH,
		Privileged:    c.isRoot(),
		Mode:          string(c.cfg.Mode),
		Provisioner:   c.provisioner.Name(),
		LoginServer:   c.cfg.Tailscale.LoginServer,
		Paths: p2papi.Paths{
			StateDir:      c.dirs.StateDir,
			StateFile:     c.dirs.StateFile,
			RunDir:        c.dirs.RunDir,
			Socket:        c.dirs.Socket,
			PidFile:       c.dirs.PidFile,
			LogFile:       c.dirs.LogFile,
			LegacySymlink: c.dirs.LegacySymlink,
		},
	}

	for _, name := range []string{binary.Tailscaled, binary.Tailscale} {
		b := p2papi.Binary{Name: name}
		path, err := c.resolver.Resolve(name)
		if err != nil {
			b.Error = err.Error()
			diag.Problems = append(diag.Problems, fmt.Sprintf("%s not found: run `make deps`", name))
		} else {
			b.Found, b.Path = true, path
		}
		diag.Binaries = append(diag.Binaries, b)
	}

	state, err := c.supervisor.State(ctx)
	if err != nil && !errors.Is(err, daemon.ErrNotRunning) {
		diag.Problems = append(diag.Problems, "daemon state unreadable: "+err.Error())
	}
	diag.Daemon = p2papi.Daemon{
		Running:      state.Running,
		PID:          state.PID,
		SocketExists: state.SocketExists,
	}
	if target, err := os.Readlink(c.dirs.LegacySymlink); err == nil {
		diag.Daemon.LegacySymlink = target
		diag.Daemon.LegacySymlinkOK = target == c.dirs.Socket
		if !diag.Daemon.LegacySymlinkOK {
			// Only third-party tooling is affected, so this is a problem rather than
			// a failure — but it is exactly what makes a bare `tailscale status`
			// disagree with `stp2p status`, which is confusing enough to name.
			diag.Problems = append(diag.Problems,
				fmt.Sprintf("%s points at %s, not %s; run `sudo stp2p fix-symlink`",
					c.dirs.LegacySymlink, target, c.dirs.Socket))
		}
	}

	switch {
	case state.Running && !state.SocketExists:
		// The failure mode that makes the next start hang, so it is called out
		// explicitly rather than left to be inferred from two booleans.
		diag.Problems = append(diag.Problems,
			"tailscaled is running but its socket is missing; run `stp2p kill-all` then `stp2p start`")
	case !state.Running:
		diag.Problems = append(diag.Problems, "tailscaled is not running; run `sudo stp2p start`")
	}

	if err := c.cfg.Validate(); err != nil {
		diag.Problems = append(diag.Problems, "config invalid: "+err.Error())
	}

	if state.Ready() {
		if status, err := c.Status(ctx); err == nil {
			diag.Status = status
			if status.BackendState == tsclient.StateNeedsLogin {
				diag.Problems = append(diag.Problems,
					"the node is not authenticated; the auth key may be expired or already used")
			}
		} else {
			diag.Problems = append(diag.Problems, "status unreadable: "+err.Error())
		}
	}

	return diag, nil
}

// tailscale builds a CLI bound to this node's socket, so no call can accidentally
// reach a different daemon.
func (c *Controller) tailscale() (TailscaleCLI, error) {
	executable, err := c.resolver.Resolve(binary.Tailscale)
	if err != nil {
		return nil, err
	}
	return c.newTailscale(executable, c.dirs.Socket), nil
}

func (c *Controller) requireRoot() error {
	if c.isRoot() {
		return nil
	}
	return ErrNeedsRoot
}

func upConfig(node *provision.NodeConfig) tsclient.UpConfig {
	return tsclient.UpConfig{
		LoginServer:     node.LoginServer,
		AuthKey:         node.AuthKey,
		Hostname:        node.Hostname,
		AcceptRoutes:    node.AcceptRoutes,
		AcceptDNS:       node.AcceptDNS,
		AdvertiseRoutes: node.AdvertiseRoutes,
		// Without --reset, routes advertised by a previous gateway session survive
		// a switch back to client mode.
		Reset: true,
	}
}

func applyTailscaleStatus(status *p2papi.Status, ts *tsclient.Status) {
	status.BackendState = ts.BackendState
	status.Connected = ts.Connected()
	status.IPv4 = ts.IPv4()
	status.MagicDNSSuffix = ts.MagicDNSSuffix
	status.AdvertisedRoutes = ts.AdvertisedRoutes()
	status.TailscaleVersion = ts.Version
	status.Health = ts.Health
	status.DNSName = ts.Self.DNSName
	if ts.Self.HostName != "" {
		status.Hostname = ts.Self.HostName
	}

	for _, peer := range ts.Peers {
		status.Peers = append(status.Peers, p2papi.Peer{
			Hostname: peer.HostName,
			DNSName:  peer.DNSName,
			IPv4:     firstIPv4(peer.TailscaleIPs),
			OS:       peer.OS,
			Online:   peer.Online,
			Routes:   peer.PrimaryRoutes,
			ExitNode: peer.ExitNode,
		})
	}
	sortPeers(status.Peers)
}

// Peers come out of a map, so they must be ordered before being reported or the
// output changes between identical runs.
func sortPeers(peers []p2papi.Peer) {
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].Hostname != peers[j].Hostname {
			return peers[i].Hostname < peers[j].Hostname
		}
		return peers[i].DNSName < peers[j].DNSName
	})
}

func firstIPv4(addrs []string) string {
	for _, addr := range addrs {
		if ip := net.ParseIP(addr); ip != nil && ip.To4() != nil {
			return addr
		}
	}
	return ""
}

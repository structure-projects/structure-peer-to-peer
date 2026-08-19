package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/structure-projects/structure-peer-to-peer/internal/config"
	"github.com/structure-projects/structure-peer-to-peer/internal/controller"
	"github.com/structure-projects/structure-peer-to-peer/internal/logging"
	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

type buildInfo struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	BuildDate  string `json:"buildDate"`
	APIVersion string `json:"apiVersion"`
}

// app holds the parsed global flags and builds the controller on demand. Nothing
// is constructed at flag-parse time, so `--help` works on a machine with no
// tailscale binaries and no config file.
type app struct {
	info buildInfo

	configFile string
	jsonOut    bool
	verbose    bool

	flags        config.Flags
	acceptRoutes bool
	acceptDNS    bool
	userspace    bool
}

func newRootCommand(info buildInfo) *cobra.Command {
	info.APIVersion = p2papi.APIVersion
	a := &app{info: info}

	root := &cobra.Command{
		Use:   "stp2p",
		Short: "Private peer-to-peer mesh client",
		Long: "stp2p supervises a bundled tailscaled against a self-hosted control plane.\n\n" +
			"Mutating commands (start, stop, restart, kill-all, fix-symlink) require root.\n" +
			"Read-only commands (status, ps, debug, config, version) do not.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       info.Version,
	}

	pf := root.PersistentFlags()
	pf.StringVarP(&a.configFile, "config", "c", "", "path to config file (default: ./configs/config.yaml, /etc/stp2p/config.yaml)")
	pf.BoolVar(&a.jsonOut, "json", false, "emit a machine-readable JSON envelope on stdout")
	pf.BoolVarP(&a.verbose, "verbose", "v", false, "enable debug logging on stderr")

	pf.StringVar(&a.flags.Mode, "mode", "", "client|gateway")
	pf.StringVar(&a.flags.Provisioner, "provisioner", "", "manual|file|mock|backend")
	pf.StringVar(&a.flags.LoginServer, "login-server", "", "control plane base URL")
	pf.StringVar(&a.flags.Hostname, "hostname", "", "node name in the tailnet (default: OS hostname)")
	pf.StringVar(&a.flags.AuthKey, "auth-key", "", "pre-auth key; prefer TAILSCALE_AUTHKEY so it stays out of shell history")
	pf.StringVar(&a.flags.NodeConfigPath, "node-config", "", "path to a pre-seeded node JSON (provisioner: file)")
	pf.StringVar(&a.flags.StateDir, "state-dir", "", "tailscaled state directory")
	pf.StringVar(&a.flags.RunDir, "run-dir", "", "tailscaled runtime directory (socket, pid)")
	pf.StringVar(&a.flags.LogFile, "log-file", "", "tailscaled log file")
	pf.StringSliceVar(&a.flags.AdvertiseRoutes, "advertise-routes", nil, "CIDRs to advertise (requires --mode=gateway)")
	pf.IntVar(&a.flags.Port, "port", 0, "tailscaled WireGuard port")
	pf.BoolVar(&a.acceptRoutes, "accept-routes", true, "accept routes advertised by peers")
	pf.BoolVar(&a.acceptDNS, "accept-dns", false, "let the control plane manage the host resolver")
	pf.BoolVar(&a.userspace, "userspace", false, "userspace networking (containers without /dev/net/tun)")

	root.AddCommand(
		a.startCommand(),
		a.stopCommand(),
		a.restartCommand(),
		a.statusCommand(),
		a.psCommand(),
		a.debugCommand(),
		a.killAllCommand(),
		a.fixSymlinkCommand(),
		a.configCommand(),
		a.versionCommand(),
	)
	return root
}

func (a *app) startCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start tailscaled and join the mesh (requires root)",
		Args:  cobra.NoArgs,
		RunE: a.command("node started", func(ctx context.Context, c *controller.Controller) (any, error) {
			if err := c.Start(ctx); err != nil {
				return nil, err
			}
			return c.Status(ctx)
		}),
	}
}

func (a *app) stopCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Disconnect and stop tailscaled (requires root)",
		Args:  cobra.NoArgs,
		RunE: a.command("node stopped", func(ctx context.Context, c *controller.Controller) (any, error) {
			return nil, c.Stop(ctx)
		}),
	}
}

func (a *app) restartCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Stop then start (requires root)",
		Args:  cobra.NoArgs,
		RunE: a.command("node restarted", func(ctx context.Context, c *controller.Controller) (any, error) {
			if err := c.Restart(ctx); err != nil {
				return nil, err
			}
			return c.Status(ctx)
		}),
	}
}

func (a *app) statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report node and tailnet state",
		Args:  cobra.NoArgs,
		RunE: a.command("", func(ctx context.Context, c *controller.Controller) (any, error) {
			return c.Status(ctx)
		}),
	}
}

func (a *app) psCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "ps",
		Short: "Report the local tailscaled process only",
		Args:  cobra.NoArgs,
		RunE: a.command("", func(ctx context.Context, c *controller.Controller) (any, error) {
			diag, err := c.Diagnose(ctx)
			if err != nil {
				return nil, err
			}
			return diag.Daemon, nil
		}),
	}
}

func (a *app) debugCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "debug",
		Aliases: []string{"doctor"},
		Short:   "Collect everything needed to explain a failure",
		Args:    cobra.NoArgs,
		RunE: a.command("", func(ctx context.Context, c *controller.Controller) (any, error) {
			return c.Diagnose(ctx)
		}),
	}
}

func (a *app) killAllCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "kill-all",
		Short: "Terminate every tailscaled and clear stale sockets (requires root)",
		Long: "Recovery path for a wedged host: a live tailscaled with no socket blocks\n" +
			"the next start, and this is what clears it.",
		Args: cobra.NoArgs,
		RunE: a.command("all tailscaled processes terminated", func(ctx context.Context, c *controller.Controller) (any, error) {
			return nil, c.KillAll(ctx)
		}),
	}
}

func (a *app) fixSymlinkCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "fix-symlink",
		Short: "Repair /var/run/tailscaled.socket (requires root)",
		Long: "stp2p always passes --socket explicitly, so this is only needed by third-party\n" +
			"tooling that runs a bare `tailscale` command.",
		Args: cobra.NoArgs,
		RunE: a.command("legacy socket symlink updated", func(ctx context.Context, c *controller.Controller) (any, error) {
			return nil, c.FixSymlink(ctx)
		}),
	}
}

// configCommand prints the merged configuration, which is the only practical way
// to debug the six-layer precedence chain.
func (a *app) configCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "config",
		Short: "Print the effective configuration with the auth key redacted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.loadConfig(cmd)
			if err != nil {
				return a.fail(cmd, err)
			}
			return a.emit(cmd, redactedConfig(cfg), "")
		},
	}
}

func (a *app) versionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.emit(cmd, a.info, "")
		},
	}
}

// command adapts a controller call to cobra: load config, build the controller,
// run, then report in whichever format was requested.
func (a *app) command(successMessage string, fn func(context.Context, *controller.Controller) (any, error)) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		ctrl, err := a.controller(cmd)
		if err != nil {
			return a.fail(cmd, err)
		}

		data, err := fn(cmd.Context(), ctrl)
		if err != nil {
			return a.fail(cmd, err)
		}
		return a.emit(cmd, data, successMessage)
	}
}

func (a *app) controller(cmd *cobra.Command) (*controller.Controller, error) {
	cfg, err := a.loadConfig(cmd)
	if err != nil {
		return nil, err
	}

	return controller.New(controller.Options{
		Config:  cfg,
		Version: a.info.Version,
		// In JSON mode logs would interleave with the document, so only warnings
		// and above are emitted; they go to stderr regardless.
		Logger: logging.New("stp2p", a.verbose, a.jsonOut),
	})
}

func (a *app) loadConfig(cmd *cobra.Command) (*config.Config, error) {
	flags := a.flags
	// Booleans are only forwarded when the user actually typed them, so a default
	// flag value cannot silently outrank the config file.
	if cmd.Flags().Changed("accept-routes") {
		flags.AcceptRoutes = &a.acceptRoutes
	}
	if cmd.Flags().Changed("accept-dns") {
		flags.AcceptDNS = &a.acceptDNS
	}
	if cmd.Flags().Changed("userspace") {
		flags.Userspace = &a.userspace
	}

	// config.Load validates before returning, so a bad config never reaches the
	// controller.
	return config.Load(config.Options{ConfigFile: a.configFile, Flags: flags})
}

// errHandled tells main that the error was already reported in the requested
// format and only the exit code is left to do.
var errHandled = errors.New("reported")

func (a *app) emit(cmd *cobra.Command, data any, message string) error {
	out := cmd.OutOrStdout()
	if a.jsonOut {
		return p2papi.Success(data).Encode(out)
	}
	return renderText(out, data, message)
}

func (a *app) fail(cmd *cobra.Command, err error) error {
	code := controller.ErrorCode(err)

	if a.jsonOut {
		// The envelope is the contract, so a failure still goes to stdout; only
		// its ok flag differs.
		if encErr := p2papi.Failure(code, err.Error()).Encode(cmd.OutOrStdout()); encErr != nil {
			return encErr
		}
		return errHandled
	}

	// Nothing useful to do if stderr itself is broken; the exit code still reports.
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "error: %s\n", err)
	if hint := hintFor(code); hint != "" {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "hint: %s\n", hint)
	}
	return errHandled
}

func hintFor(code string) string {
	switch code {
	case p2papi.CodeNeedsRoot:
		return "re-run with sudo; `status`, `ps` and `debug` work without it"
	case p2papi.CodeMissingAuthKey:
		return "export TAILSCALE_AUTHKEY=... or set provision.manual.authKey in the config file"
	case p2papi.CodeBinaryNotFound:
		return "run `make deps` to download tailscale and tailscaled into ./bin"
	case p2papi.CodeNotImplemented:
		return "backend provisioning is not available yet; use --provisioner=manual with a key"
	default:
		return ""
	}
}

func redactedConfig(cfg *config.Config) *config.Config {
	clone := *cfg
	if clone.Provision.Manual.AuthKey != "" {
		clone.Provision.Manual.AuthKey = "REDACTED"
	}
	return &clone
}

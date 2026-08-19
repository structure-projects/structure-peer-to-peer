package tsclient

import (
	"strconv"
	"strings"
	"time"
)

// DefaultUpTimeout bounds how long `tailscale up` waits for the node to reach
// Running. Without a limit it waits forever: against an unreachable control plane
// the daemon keeps retrying and the command never returns, so `stp2p start` looks
// hung with no output. Not a config key yet, for the same reason as
// daemon.DefaultReadyTimeout — injectable here, promoted if it ever flakes.
const DefaultUpTimeout = 60 * time.Second

// UpConfig is everything `tailscale up` needs. It mirrors the fields of a
// provisioned NodeConfig, kept separate so provisioning can change shape without
// touching the CLI layer.
type UpConfig struct {
	LoginServer     string
	AuthKey         string
	Hostname        string
	AcceptRoutes    bool
	AcceptDNS       bool
	AdvertiseRoutes []string
	// Reset clears settings from a previous session that are not re-specified,
	// which is what makes switching between client and gateway roles reliable.
	Reset bool
	// Timeout overrides DefaultUpTimeout. Zero means the default.
	Timeout time.Duration
}

// BuildUpArgs renders the argument list. accept-dns is always passed explicitly:
// its upstream default has changed before, and silently inheriting DNS from the
// control plane rewrites the host's resolver.
func BuildUpArgs(cfg UpConfig) []string {
	args := []string{"up"}

	if cfg.LoginServer != "" {
		args = append(args, "--login-server="+cfg.LoginServer)
	}
	if cfg.AuthKey != "" {
		args = append(args, "--authkey="+cfg.AuthKey)
	}
	if cfg.Hostname != "" {
		args = append(args, "--hostname="+cfg.Hostname)
	}

	args = append(args,
		"--accept-routes="+strconv.FormatBool(cfg.AcceptRoutes),
		"--accept-dns="+strconv.FormatBool(cfg.AcceptDNS),
	)

	if len(cfg.AdvertiseRoutes) > 0 {
		args = append(args, "--advertise-routes="+strings.Join(cfg.AdvertiseRoutes, ","))
	}
	if cfg.Reset {
		args = append(args, "--reset")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultUpTimeout
	}
	args = append(args, "--timeout="+timeout.String())
	return args
}

// redactArgs replaces the auth key so it never reaches a log sink.
func redactArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.HasPrefix(a, "--authkey=") {
			out[i] = "--authkey=REDACTED"
			continue
		}
		out[i] = a
	}
	return out
}

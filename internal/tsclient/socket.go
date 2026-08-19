package tsclient

// socketFlag is how the tailscale CLI is told which daemon to talk to.
//
// The reference shell implementation exported TAILSCALE_SOCKET before every
// invocation, but that variable is not read by the CLI (verified against 1.92.3,
// whose only socket input is this flag, defaulting to /var/run/tailscaled.socket).
// The reference worked because it also maintained the legacy symlink at that
// default path. Relying on the symlink means a stale or missing link silently
// routes commands to whatever other tailscaled the host has — the hardest class
// of bug to diagnose here. So the flag is prepended to every invocation, and the
// symlink is kept only for third-party tooling that runs bare `tailscale`.
const socketFlag = "--socket"

// withSocket prefixes the global socket flag to a subcommand's arguments. It is
// unconditional on purpose: an empty socket is rejected by the caller rather than
// quietly omitted here, because omitting it is what sends a command to the wrong
// daemon.
func withSocket(socket string, args []string) []string {
	out := make([]string, 0, len(args)+1)
	out = append(out, socketFlag+"="+socket)
	return append(out, args...)
}

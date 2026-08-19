// Package tsclient wraps the official tailscale CLI. Every invocation goes
// through here so the daemon socket can never be left implicit.
package tsclient

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	"go.uber.org/zap"
)

// Client runs tailscale subcommands against one specific daemon socket.
type Client struct {
	executable string
	socket     string
	log        *zap.Logger
	// run executes the command; tests replace it.
	run func(ctx context.Context, name string, args []string) ([]byte, error)
}

// New returns a Client for the given tailscale executable and daemon socket.
func New(executable, socket string, log *zap.Logger) *Client {
	if log == nil {
		log = zap.NewNop()
	}
	return &Client{
		executable: executable,
		socket:     socket,
		log:        log,
		run:        runCommand,
	}
}

// Up connects the node to the control plane.
func (c *Client) Up(ctx context.Context, cfg UpConfig) error {
	args := BuildUpArgs(cfg)
	c.log.Info("connecting", zap.Strings("args", redactArgs(args)))

	_, err := c.exec(ctx, args)
	return err
}

// Down disconnects the node but leaves the daemon running.
func (c *Client) Down(ctx context.Context) error {
	_, err := c.exec(ctx, []string{"down"})
	return err
}

// Status returns the parsed projection of `tailscale status --json`.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	out, err := c.run(ctx, c.executable, withSocket(c.socket, []string{"status", "--json"}))

	// The CLI exits non-zero when the tailnet is merely disconnected, while
	// still printing a complete status document. A parsable body is the more
	// reliable signal, so it wins over the exit code.
	if status, parseErr := ParseStatus(out); parseErr == nil {
		return status, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tsclient: tailscale status: %w: %s", err, trim(out))
	}
	return nil, fmt.Errorf("tsclient: unparsable status output: %s", trim(out))
}

// Version reports the version of the tailscale CLI being driven.
func (c *Client) Version(ctx context.Context) (string, error) {
	out, err := c.exec(ctx, []string{"version"})
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.TrimSpace(line), nil
}

func (c *Client) exec(ctx context.Context, args []string) ([]byte, error) {
	if err := c.check(); err != nil {
		return nil, err
	}

	out, err := c.run(ctx, c.executable, withSocket(c.socket, args))
	if err != nil {
		return nil, fmt.Errorf("tsclient: tailscale %s: %w: %s", args[0], err, trim(out))
	}
	return out, nil
}

// check refuses to run at all rather than run against an unknown daemon: with no
// socket the CLI falls back to /var/run/tailscaled.socket, which on a host with a
// system-installed tailscaled is a different daemon entirely.
func (c *Client) check() error {
	if c.executable == "" {
		return fmt.Errorf("tsclient: tailscale executable is not set")
	}
	if c.socket == "" {
		return fmt.Errorf("tsclient: daemon socket is not set")
	}
	return nil
}

func runCommand(ctx context.Context, name string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err := cmd.Run()
	return buf.Bytes(), err
}

func trim(out []byte) string { return strings.TrimSpace(string(out)) }

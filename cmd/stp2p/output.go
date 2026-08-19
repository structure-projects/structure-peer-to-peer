package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/structure-projects/structure-peer-to-peer/internal/config"
	"github.com/structure-projects/structure-peer-to-peer/pkg/p2papi"
)

// renderText is the human-facing half of every command. The JSON envelope is the
// machine contract; this exists so an operator does not have to read JSON.
func renderText(w io.Writer, data any, successMessage string) error {
	switch v := data.(type) {
	case nil:
		if successMessage == "" {
			return nil
		}
		out := &errWriter{w: w}
		out.printf("%s\n", successMessage)
		return out.err
	case *p2papi.Status:
		return renderStatus(w, v, successMessage)
	case *p2papi.Diagnostics:
		return renderDiagnostics(w, v)
	case p2papi.Daemon:
		return renderDaemon(w, v)
	case *config.Config:
		return renderConfig(w, v)
	case buildInfo:
		out := &errWriter{w: w}
		out.printf("stp2p %s (%s, built %s, api %s)\n", v.Version, v.Commit, v.BuildDate, v.APIVersion)
		return out.err
	default:
		out := &errWriter{w: w}
		out.printf("%v\n", data)
		return out.err
	}
}

func renderStatus(w io.Writer, s *p2papi.Status, successMessage string) error {
	out := &errWriter{w: w}
	if successMessage != "" {
		out.printf("%s\n\n", successMessage)
	}

	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	row(tw, "state", stateLabel(s))
	row(tw, "mode", s.Mode)
	row(tw, "hostname", s.Hostname)
	row(tw, "ipv4", s.IPv4)
	row(tw, "dns name", s.DNSName)
	row(tw, "login server", s.LoginServer)
	row(tw, "daemon", daemonLabel(s))
	row(tw, "socket", s.Socket)
	row(tw, "tailscale", s.TailscaleVersion)
	if len(s.AdvertisedRoutes) > 0 {
		row(tw, "advertising", strings.Join(s.AdvertisedRoutes, ", "))
	}
	out.flush(tw)

	for _, h := range s.Health {
		out.printf("health: %s\n", h)
	}

	if len(s.Peers) == 0 {
		return out.err
	}

	out.printf("\npeers (%d)\n", len(s.Peers))
	pw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	writeCells(pw, "  HOST", "IPV4", "OS", "STATE", "ROUTES")
	for _, p := range s.Peers {
		state := "offline"
		if p.Online {
			state = "online"
		}
		writeCells(pw, "  "+p.Hostname, dash(p.IPv4), dash(p.OS), state, dash(strings.Join(p.Routes, ",")))
	}
	out.flush(pw)
	return out.err
}

func renderDaemon(w io.Writer, d p2papi.Daemon) error {
	out := &errWriter{w: w}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	row(tw, "running", fmt.Sprintf("%t", d.Running))
	if d.PID != 0 {
		row(tw, "pid", fmt.Sprintf("%d", d.PID))
	}
	row(tw, "socket exists", fmt.Sprintf("%t", d.SocketExists))
	if d.LegacySymlink != "" {
		row(tw, "legacy symlink", d.LegacySymlink)
	}
	out.flush(tw)
	return out.err
}

func renderDiagnostics(w io.Writer, d *p2papi.Diagnostics) error {
	out := &errWriter{w: w}

	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	row(tw, "client", d.ClientVersion)
	row(tw, "platform", d.Platform)
	row(tw, "privileged", fmt.Sprintf("%t", d.Privileged))
	row(tw, "mode", d.Mode)
	row(tw, "provisioner", d.Provisioner)
	row(tw, "login server", d.LoginServer)
	out.flush(tw)

	out.printf("\npaths\n")
	pw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	row(pw, "  state file", d.Paths.StateFile)
	row(pw, "  socket", d.Paths.Socket)
	row(pw, "  pid file", d.Paths.PidFile)
	row(pw, "  log file", d.Paths.LogFile)
	row(pw, "  legacy symlink", d.Paths.LegacySymlink)
	out.flush(pw)

	out.printf("\nbinaries\n")
	bw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, b := range d.Binaries {
		value := b.Path
		if !b.Found {
			value = "NOT FOUND"
		}
		row(bw, "  "+b.Name, value)
	}
	out.flush(bw)

	out.printf("\ndaemon\n")
	if err := renderDaemon(out, d.Daemon); err != nil {
		return err
	}

	if d.Status != nil {
		out.printf("\nstatus\n")
		if err := renderStatus(out, d.Status, ""); err != nil {
			return err
		}
	}

	// Printed last because this is what the reader is looking for.
	if len(d.Problems) == 0 {
		out.printf("\nno problems detected\n")
		return out.err
	}
	out.printf("\nproblems (%d)\n", len(d.Problems))
	for _, p := range d.Problems {
		out.printf("  - %s\n", p)
	}
	return out.err
}

func renderConfig(w io.Writer, cfg *config.Config) error {
	out := &errWriter{w: w}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	row(tw, "apiVersion", cfg.APIVersion)
	row(tw, "mode", string(cfg.Mode))
	row(tw, "provisioner", string(cfg.Provisioner))
	row(tw, "tailscale.version", cfg.Tailscale.Version)
	row(tw, "tailscale.loginServer", cfg.Tailscale.LoginServer)
	row(tw, "tailscale.port", fmt.Sprintf("%d", cfg.Tailscale.Port))
	row(tw, "tailscale.hostname", cfg.Tailscale.Hostname)
	row(tw, "tailscale.acceptRoutes", fmt.Sprintf("%t", cfg.Tailscale.AcceptRoutes))
	row(tw, "tailscale.acceptDns", fmt.Sprintf("%t", cfg.Tailscale.AcceptDNS))
	row(tw, "tailscale.advertiseRoutes", dash(strings.Join(cfg.Tailscale.AdvertiseRoutes, ",")))
	row(tw, "tailscale.userspace", fmt.Sprintf("%t", cfg.Tailscale.Userspace))
	row(tw, "provision.manual.authKey", dash(cfg.Provision.Manual.AuthKey))
	row(tw, "provision.file.path", dash(cfg.Provision.File.Path))
	row(tw, "provision.backend.baseUrl", dash(cfg.Provision.Backend.BaseURL))
	out.flush(tw)
	return out.err
}

// errWriter latches the first write error so the renderers stay readable. Output
// goes to a terminal or a buffer, where a partial write cannot be recovered from
// anyway — it only needs to be reported once, at the end.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) Write(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	n, err := e.w.Write(p)
	if err != nil {
		e.err = err
	}
	return n, err
}

func (e *errWriter) printf(format string, args ...any) {
	if e.err != nil {
		return
	}
	_, e.err = fmt.Fprintf(e.w, format, args...)
}

// flush is where a tabwriter's buffered output — and therefore any write error from
// the rows fed into it — actually reaches the underlying writer.
func (e *errWriter) flush(tw *tabwriter.Writer) {
	if err := tw.Flush(); err != nil && e.err == nil {
		e.err = err
	}
}

// row and writeCells write into a tabwriter, which buffers; the error surfaces at
// Flush, so there is nothing useful to check here.
func row(w io.Writer, label, value string) {
	_, _ = fmt.Fprintf(w, "%s:\t%s\n", label, dash(value))
}

func writeCells(w io.Writer, cells ...string) {
	_, _ = fmt.Fprintln(w, strings.Join(cells, "\t"))
}

func dash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

func stateLabel(s *p2papi.Status) string {
	if s.Connected {
		return "connected"
	}
	return strings.ToLower(s.BackendState)
}

func daemonLabel(s *p2papi.Status) string {
	if !s.DaemonRunning {
		return "stopped"
	}
	if s.PID == 0 {
		return "running"
	}
	return fmt.Sprintf("running (pid %d)", s.PID)
}

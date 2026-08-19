package tsclient

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"
)

// Backend states reported by tailscaled. This is the state machine the CLI and
// the future GUI drive their output from.
const (
	StateRunning    = "Running"
	StateNeedsLogin = "NeedsLogin"
	StateStopped    = "Stopped"
	StateStarting   = "Starting"
	StateNoState    = "NoState"
)

// Status is a deliberately minimal projection of `tailscale status --json`.
//
// Importing tailscale.com/ipn/ipnstate would pull most of the Tailscale module
// graph into this binary for a handful of fields. A local struct also means an
// upstream field addition is ignored instead of breaking the build.
type Status struct {
	Version        string          `json:"version"`
	BackendState   string          `json:"backendState"`
	AuthURL        string          `json:"authUrl,omitempty"`
	TailscaleIPs   []string        `json:"tailscaleIps,omitempty"`
	MagicDNSSuffix string          `json:"magicDnsSuffix,omitempty"`
	Health         []string        `json:"health,omitempty"`
	Self           Peer            `json:"self"`
	Peers          map[string]Peer `json:"peers,omitempty"`
}

// Peer is the subset of a node's status this project uses: identity, addresses,
// reachability and advertised routes.
type Peer struct {
	ID            string    `json:"id,omitempty"`
	HostName      string    `json:"hostName,omitempty"`
	DNSName       string    `json:"dnsName,omitempty"`
	OS            string    `json:"os,omitempty"`
	TailscaleIPs  []string  `json:"tailscaleIps,omitempty"`
	PrimaryRoutes []string  `json:"primaryRoutes,omitempty"`
	Relay         string    `json:"relay,omitempty"`
	Online        bool      `json:"online"`
	Active        bool      `json:"active"`
	ExitNode      bool      `json:"exitNode"`
	LastSeen      time.Time `json:"lastSeen,omitempty"`
	RxBytes       int64     `json:"rxBytes,omitempty"`
	TxBytes       int64     `json:"txBytes,omitempty"`
}

// wireStatus mirrors the upstream JSON field names. Keeping it separate from
// Status lets our own JSON output use lowerCamelCase without being tied to
// upstream's capitalisation.
type wireStatus struct {
	Version        string              `json:"Version"`
	BackendState   string              `json:"BackendState"`
	AuthURL        string              `json:"AuthURL"`
	TailscaleIPs   []string            `json:"TailscaleIPs"`
	MagicDNSSuffix string              `json:"MagicDNSSuffix"`
	Health         []string            `json:"Health"`
	Self           wirePeer            `json:"Self"`
	Peer           map[string]wirePeer `json:"Peer"`
}

type wirePeer struct {
	ID            string    `json:"ID"`
	HostName      string    `json:"HostName"`
	DNSName       string    `json:"DNSName"`
	OS            string    `json:"OS"`
	TailscaleIPs  []string  `json:"TailscaleIPs"`
	PrimaryRoutes []string  `json:"PrimaryRoutes"`
	Relay         string    `json:"Relay"`
	Online        bool      `json:"Online"`
	Active        bool      `json:"Active"`
	ExitNode      bool      `json:"ExitNode"`
	LastSeen      time.Time `json:"LastSeen"`
	RxBytes       int64     `json:"RxBytes"`
	TxBytes       int64     `json:"TxBytes"`
}

// ParseStatus decodes the daemon's JSON status.
func ParseStatus(data []byte) (*Status, error) {
	var wire wireStatus
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, fmt.Errorf("tsclient: parse status: %w", err)
	}
	if wire.BackendState == "" {
		return nil, fmt.Errorf("tsclient: parse status: no BackendState in daemon output")
	}

	status := &Status{
		Version:        wire.Version,
		BackendState:   wire.BackendState,
		AuthURL:        wire.AuthURL,
		TailscaleIPs:   wire.TailscaleIPs,
		MagicDNSSuffix: wire.MagicDNSSuffix,
		Health:         wire.Health,
		Self:           wire.Self.toPeer(),
	}

	if len(wire.Peer) > 0 {
		status.Peers = make(map[string]Peer, len(wire.Peer))
		for key, p := range wire.Peer {
			status.Peers[key] = p.toPeer()
		}
	}
	return status, nil
}

func (w wirePeer) toPeer() Peer {
	return Peer{
		ID:            w.ID,
		HostName:      w.HostName,
		DNSName:       strings.TrimSuffix(w.DNSName, "."),
		OS:            w.OS,
		TailscaleIPs:  w.TailscaleIPs,
		PrimaryRoutes: w.PrimaryRoutes,
		Relay:         w.Relay,
		Online:        w.Online,
		Active:        w.Active,
		ExitNode:      w.ExitNode,
		LastSeen:      w.LastSeen,
		RxBytes:       w.RxBytes,
		TxBytes:       w.TxBytes,
	}
}

// Connected reports whether the node is up on the tailnet.
func (s *Status) Connected() bool { return s.BackendState == StateRunning }

// NeedsLogin reports whether the daemon is waiting for credentials, which means
// the auth key was missing, rejected or expired.
func (s *Status) NeedsLogin() bool { return s.BackendState == StateNeedsLogin }

// IPv4 returns the node's tailnet IPv4 address, the one users actually quote.
func (s *Status) IPv4() string {
	for _, candidates := range [][]string{s.Self.TailscaleIPs, s.TailscaleIPs} {
		for _, addr := range candidates {
			if ip := net.ParseIP(addr); ip != nil && ip.To4() != nil {
				return addr
			}
		}
	}
	return ""
}

// AdvertisedRoutes are the routes this node is currently serving as a gateway.
func (s *Status) AdvertisedRoutes() []string { return s.Self.PrimaryRoutes }

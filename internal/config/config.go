// Package config defines the client configuration schema, its defaults and the
// validation rules that keep client and gateway on a single code path.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// APIVersion is the only config schema version this build understands.
const APIVersion = "v1alpha1"

// Mode decides whether this node only consumes the mesh or also advertises
// routes into it.
type Mode string

const (
	ModeClient  Mode = "client"
	ModeGateway Mode = "gateway"
)

// ProvisionerKind selects which Provisioner implementation supplies the node
// credentials.
type ProvisionerKind string

const (
	ProvisionerManual  ProvisionerKind = "manual"
	ProvisionerFile    ProvisionerKind = "file"
	ProvisionerMock    ProvisionerKind = "mock"
	ProvisionerBackend ProvisionerKind = "backend"
)

// Config is the fully merged configuration.
type Config struct {
	APIVersion  string          `mapstructure:"apiVersion" json:"apiVersion"`
	Mode        Mode            `mapstructure:"mode" json:"mode"`
	Provisioner ProvisionerKind `mapstructure:"provisioner" json:"provisioner"`
	Tailscale   Tailscale       `mapstructure:"tailscale" json:"tailscale"`
	Paths       Paths           `mapstructure:"paths" json:"paths"`
	Provision   Provision       `mapstructure:"provision" json:"provision"`
}

// Tailscale holds everything that ends up on the tailscaled/tailscale command
// lines.
type Tailscale struct {
	Version         string   `mapstructure:"version" json:"version"`
	LoginServer     string   `mapstructure:"loginServer" json:"loginServer"`
	Port            int      `mapstructure:"port" json:"port"`
	Hostname        string   `mapstructure:"hostname" json:"hostname"`
	AcceptRoutes    bool     `mapstructure:"acceptRoutes" json:"acceptRoutes"`
	AcceptDNS       bool     `mapstructure:"acceptDns" json:"acceptDns"`
	AdvertiseRoutes []string `mapstructure:"advertiseRoutes" json:"advertiseRoutes"`
	Userspace       bool     `mapstructure:"userspace" json:"userspace"`
}

// Paths are user overrides; empty values fall back to the platform defaults in
// internal/paths.
type Paths struct {
	StateDir string `mapstructure:"stateDir" json:"stateDir"`
	RunDir   string `mapstructure:"runDir" json:"runDir"`
	LogFile  string `mapstructure:"logFile" json:"logFile"`
}

// Provision carries the per-implementation settings for each Provisioner.
type Provision struct {
	Manual  ManualProvision  `mapstructure:"manual" json:"manual"`
	File    FileProvision    `mapstructure:"file" json:"file"`
	Backend BackendProvision `mapstructure:"backend" json:"backend"`
}

type ManualProvision struct {
	AuthKey string `mapstructure:"authKey" json:"authKey"`
}

type FileProvision struct {
	Path string `mapstructure:"path" json:"path"`
}

type BackendProvision struct {
	BaseURL  string `mapstructure:"baseUrl" json:"baseUrl"`
	ClientID string `mapstructure:"clientId" json:"clientId"`
}

// Defaults returns the base layer that every other source is merged on top of.
func Defaults() Config {
	return Config{
		APIVersion:  APIVersion,
		Mode:        ModeClient,
		Provisioner: ProvisionerManual,
		Tailscale: Tailscale{
			Version:      DefaultTailscaleVersion,
			LoginServer:  DefaultLoginServer,
			Port:         DefaultPort,
			AcceptRoutes: true,
			AcceptDNS:    false,
		},
	}
}

// Defaults that are also referenced by scripts and docs.
const (
	DefaultTailscaleVersion = "1.92.3"
	DefaultLoginServer      = "https://api.network.structured.cn"
	DefaultPort             = 41641
)

// Validate reports every problem it finds at once, so a misconfigured file
// needs one round trip to fix rather than one per field.
func (c *Config) Validate() error {
	var errs []error

	if c.APIVersion != APIVersion {
		errs = append(errs, fmt.Errorf("apiVersion: got %q, want %q", c.APIVersion, APIVersion))
	}

	switch c.Mode {
	case ModeClient, ModeGateway:
	default:
		errs = append(errs, fmt.Errorf("mode: got %q, want %q or %q", c.Mode, ModeClient, ModeGateway))
	}

	switch c.Provisioner {
	case ProvisionerManual, ProvisionerMock, ProvisionerBackend:
	case ProvisionerFile:
		if c.Provision.File.Path == "" {
			errs = append(errs, errors.New("provision.file.path: required when provisioner is \"file\""))
		}
	default:
		errs = append(errs, fmt.Errorf("provisioner: unknown kind %q", c.Provisioner))
	}

	if err := validateLoginServer(c.Tailscale.LoginServer); err != nil {
		errs = append(errs, err)
	}

	if c.Tailscale.Port < 1 || c.Tailscale.Port > 65535 {
		errs = append(errs, fmt.Errorf("tailscale.port: %d out of range 1-65535", c.Tailscale.Port))
	}

	for _, r := range c.Tailscale.AdvertiseRoutes {
		if _, _, err := net.ParseCIDR(r); err != nil {
			errs = append(errs, fmt.Errorf("tailscale.advertiseRoutes: %q is not a CIDR", r))
		}
	}

	// This pair of checks is what keeps client and gateway a single code path:
	// the only legal difference between them is whether routes are advertised.
	switch c.Mode {
	case ModeGateway:
		if len(c.Tailscale.AdvertiseRoutes) == 0 {
			errs = append(errs, errors.New("tailscale.advertiseRoutes: required when mode is \"gateway\""))
		}
	case ModeClient:
		if len(c.Tailscale.AdvertiseRoutes) > 0 {
			errs = append(errs, errors.New("tailscale.advertiseRoutes: must be empty when mode is \"client\"; set mode to \"gateway\" to advertise routes"))
		}
	}

	return errors.Join(errs...)
}

// validateLoginServer refuses plaintext control-plane URLs, because the auth key
// travels to that host. Loopback is exempted so a local Headscale can be used
// during development.
func validateLoginServer(raw string) error {
	if raw == "" {
		return errors.New("tailscale.loginServer: required")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("tailscale.loginServer: %w", err)
	}
	if u.Host == "" {
		return fmt.Errorf("tailscale.loginServer: %q is not an absolute URL", raw)
	}

	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopback(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("tailscale.loginServer: %q uses http; https is required for non-loopback hosts", raw)
	default:
		return fmt.Errorf("tailscale.loginServer: unsupported scheme %q", u.Scheme)
	}
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

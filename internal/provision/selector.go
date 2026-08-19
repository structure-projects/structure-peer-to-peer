package provision

import (
	"fmt"

	"github.com/structure-projects/structure-peer-to-peer/internal/config"
)

// MockAuthKey is the placeholder credential the mock provisioner hands out. It is
// intentionally not shaped like a real Tailscale key, so it can never be mistaken
// for one in logs or by the secret scanner.
const MockAuthKey = "mock-auth-key"

// New builds the Provisioner named by cfg.Provisioner.
//
// Every implementation inherits the tailscale settings from cfg and supplies only
// the credential, which is what lets the same start path serve a hand-set key and
// a server-issued one.
func New(cfg *config.Config) (Provisioner, error) {
	base := BaseNodeConfig(cfg)

	switch cfg.Provisioner {
	case config.ProvisionerManual:
		return NewManual(base, cfg.Provision.Manual.AuthKey), nil
	case config.ProvisionerFile:
		return NewFile(cfg.Provision.File.Path, base), nil
	case config.ProvisionerMock:
		mock := base
		mock.AuthKey = MockAuthKey
		return NewMock(&mock), nil
	case config.ProvisionerBackend:
		return NewBackend(cfg.Provision.Backend.BaseURL, cfg.Provision.Backend.ClientID), nil
	default:
		return nil, fmt.Errorf("unknown provisioner %q", cfg.Provisioner)
	}
}

// BaseNodeConfig projects the configuration onto the parts of NodeConfig that do
// not depend on the credential source.
func BaseNodeConfig(cfg *config.Config) NodeConfig {
	return NodeConfig{
		LoginServer:     cfg.Tailscale.LoginServer,
		Hostname:        cfg.Tailscale.Hostname,
		AcceptRoutes:    cfg.Tailscale.AcceptRoutes,
		AcceptDNS:       cfg.Tailscale.AcceptDNS,
		AdvertiseRoutes: cfg.Tailscale.AdvertiseRoutes,
	}
}

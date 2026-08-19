package provision

import (
	"context"
	"fmt"
)

// Manual is the CLI and Docker path: the operator supplies the key and nothing
// is fetched over the network.
//
// It does not re-implement the flag/env/file precedence itself — config.Load has
// already collapsed those layers into a single value by the time it gets here.
type Manual struct {
	base    NodeConfig
	authKey string
}

func NewManual(base NodeConfig, authKey string) *Manual {
	return &Manual{base: base, authKey: authKey}
}

func (m *Manual) Name() string { return "manual" }

func (m *Manual) Fetch(_ context.Context) (*NodeConfig, error) {
	if m.authKey == "" {
		// Naming the three places a key can come from is the whole value this
		// implementation adds over a bare validation failure.
		return nil, fmt.Errorf("%w: set --auth-key, TAILSCALE_AUTHKEY, or provision.manual.authKey", ErrMissingAuthKey)
	}

	cfg := m.base
	cfg.AuthKey = m.authKey
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("manual provisioner: %w", err)
	}
	return &cfg, nil
}

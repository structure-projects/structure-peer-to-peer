// Package provision obtains the credentials a node needs to join the mesh. The
// interface is the seam between the two models this project must serve: CLI and
// Docker set a key by hand, while desktop and mobile will pull one from the
// management backend after the user authenticates.
package provision

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotImplemented is returned by provisioners whose backing service does not
// exist yet.
var ErrNotImplemented = errors.New("provisioner not implemented")

// ErrMissingAuthKey means no credential was found in any of the configured
// locations.
var ErrMissingAuthKey = errors.New("no auth key configured")

// NodeConfig is the result of one provisioning round.
//
// It lives in internal/ rather than pkg/ on purpose: the management API contract
// is not settled, so this shape must stay free to change without breaking a
// published Go contract.
type NodeConfig struct {
	LoginServer     string   `json:"loginServer"`
	AuthKey         string   `json:"authKey"`
	Hostname        string   `json:"hostname"`
	AcceptRoutes    bool     `json:"acceptRoutes"`
	AcceptDNS       bool     `json:"acceptDns"`
	AdvertiseRoutes []string `json:"advertiseRoutes,omitempty"`
	// Tags carries Headscale ACL tags; unused in Phase 1 but part of the
	// pre-auth key semantics the server will eventually pin down.
	Tags []string `json:"tags,omitempty"`
	// Expiry lets the client say "your key expired" instead of surfacing an
	// opaque control-plane rejection. Zero means unknown.
	Expiry time.Time `json:"expiry,omitzero"`
}

// Validate checks that the config is usable for `tailscale up`.
func (c *NodeConfig) Validate() error {
	var errs []error

	if c.LoginServer == "" {
		errs = append(errs, errors.New("loginServer is empty"))
	}
	if c.AuthKey == "" {
		errs = append(errs, ErrMissingAuthKey)
	}
	if !c.Expiry.IsZero() && time.Now().After(c.Expiry) {
		errs = append(errs, fmt.Errorf("auth key expired at %s", c.Expiry.Format(time.RFC3339)))
	}
	return errors.Join(errs...)
}

// Provisioner supplies node credentials.
type Provisioner interface {
	// Name identifies the implementation in logs and error messages.
	Name() string
	Fetch(ctx context.Context) (*NodeConfig, error)
}

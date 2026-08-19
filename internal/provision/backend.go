package provision

import (
	"context"
	"fmt"
)

// Backend is the seam for the desktop and mobile flow: authenticate against the
// portal, then exchange the resulting token for a NodeConfig from the management
// API. Neither endpoint exists yet, so this deliberately fails at use rather than
// at construction — config naming `provisioner: backend` must still load and
// validate, so deployments can be staged before the server ships.
//
// See backend_contract.md for the protocol the server has to satisfy.
type Backend struct {
	baseURL  string
	clientID string
}

func NewBackend(baseURL, clientID string) *Backend {
	return &Backend{baseURL: baseURL, clientID: clientID}
}

func (b *Backend) Name() string { return "backend" }

func (b *Backend) Fetch(_ context.Context) (*NodeConfig, error) {
	return nil, fmt.Errorf(
		"%w: backend provisioning (baseUrl=%q clientId=%q) needs the management API, see internal/provision/backend_contract.md; use provisioner \"manual\" or \"file\" until it ships",
		ErrNotImplemented, b.baseURL, b.clientID)
}

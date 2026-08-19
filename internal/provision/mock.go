package provision

import "context"

// Mock returns a canned config so the start/stop path can be exercised without a
// real control plane. Selecting it in config is also the fastest way to check
// that everything up to `tailscale up` is wired correctly.
type Mock struct {
	Config *NodeConfig
	Err    error
	// Calls counts Fetch invocations so orchestration tests can assert the
	// provisioner was consulted exactly once per start.
	Calls int
}

func NewMock(cfg *NodeConfig) *Mock { return &Mock{Config: cfg} }

func (m *Mock) Name() string { return "mock" }

func (m *Mock) Fetch(_ context.Context) (*NodeConfig, error) {
	m.Calls++
	if m.Err != nil {
		return nil, m.Err
	}
	cfg := *m.Config
	return &cfg, nil
}

package provision

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/structure-projects/structure-peer-to-peer/internal/config"
)

func testBase() NodeConfig {
	return NodeConfig{
		LoginServer:  "https://api.network.structured.cn",
		Hostname:     "macbookpro",
		AcceptRoutes: true,
	}
}

func TestNodeConfigValidate(t *testing.T) {
	cases := []struct {
		name    string
		cfg     NodeConfig
		wantErr string
	}{
		{
			name: "complete",
			cfg:  NodeConfig{LoginServer: "https://cp.example.com", AuthKey: "k"},
		},
		{
			name:    "missing login server",
			cfg:     NodeConfig{AuthKey: "k"},
			wantErr: "loginServer is empty",
		},
		{
			name:    "missing auth key",
			cfg:     NodeConfig{LoginServer: "https://cp.example.com"},
			wantErr: "no auth key configured",
		},
		{
			name:    "expired key",
			cfg:     NodeConfig{LoginServer: "https://cp.example.com", AuthKey: "k", Expiry: time.Now().Add(-time.Hour)},
			wantErr: "expired",
		},
		{
			name: "future expiry is fine",
			cfg:  NodeConfig{LoginServer: "https://cp.example.com", AuthKey: "k", Expiry: time.Now().Add(time.Hour)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestNodeConfigValidateReportsEveryProblem(t *testing.T) {
	err := (&NodeConfig{}).Validate()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "loginServer")
	assert.ErrorIs(t, err, ErrMissingAuthKey)
}

func TestManualFetchInheritsBaseAndAddsKey(t *testing.T) {
	cfg, err := NewManual(testBase(), "tskey-auth-example").Fetch(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "manual", NewManual(testBase(), "k").Name())
	assert.Equal(t, "tskey-auth-example", cfg.AuthKey)
	assert.Equal(t, "https://api.network.structured.cn", cfg.LoginServer)
	assert.Equal(t, "macbookpro", cfg.Hostname)
	assert.True(t, cfg.AcceptRoutes)
}

// An empty key is by far the most common misconfiguration, so the error has to
// name every place it can be set.
func TestManualFetchWithoutKeyNamesEverySource(t *testing.T) {
	_, err := NewManual(testBase(), "").Fetch(context.Background())

	require.ErrorIs(t, err, ErrMissingAuthKey)
	assert.Contains(t, err.Error(), "--auth-key")
	assert.Contains(t, err.Error(), "TAILSCALE_AUTHKEY")
	assert.Contains(t, err.Error(), "provision.manual.authKey")
}

func TestManualFetchRejectsIncompleteBase(t *testing.T) {
	_, err := NewManual(NodeConfig{}, "tskey-auth-example").Fetch(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "loginServer")
}

func writeNodeFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "node.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// Keys the file omits must fall back to the configured values, so a seed file can
// carry nothing but the credential.
func TestFileFetchOverlaysOntoBase(t *testing.T) {
	path := writeNodeFile(t, `{"authKey":"tskey-auth-fromfile"}`)

	cfg, err := NewFile(path, testBase()).Fetch(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "file", NewFile(path, testBase()).Name())
	assert.Equal(t, "tskey-auth-fromfile", cfg.AuthKey)
	assert.Equal(t, "https://api.network.structured.cn", cfg.LoginServer)
	assert.Equal(t, "macbookpro", cfg.Hostname)
	assert.True(t, cfg.AcceptRoutes)
}

func TestFileFetchOverridesBase(t *testing.T) {
	path := writeNodeFile(t, `{
      "loginServer": "https://staging.example.com",
      "authKey": "tskey-auth-fromfile",
      "hostname": "netgateway",
      "acceptRoutes": false,
      "advertiseRoutes": ["172.24.0.0/16"],
      "tags": ["tag:gateway"],
      "expiry": "2027-01-01T00:00:00Z"
    }`)

	cfg, err := NewFile(path, testBase()).Fetch(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "https://staging.example.com", cfg.LoginServer)
	assert.Equal(t, "netgateway", cfg.Hostname)
	assert.False(t, cfg.AcceptRoutes)
	assert.Equal(t, []string{"172.24.0.0/16"}, cfg.AdvertiseRoutes)
	assert.Equal(t, []string{"tag:gateway"}, cfg.Tags)
	assert.Equal(t, 2027, cfg.Expiry.Year())
}

func TestFileFetchErrors(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		_, err := NewFile(filepath.Join(t.TempDir(), "absent.json"), testBase()).Fetch(context.Background())
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("malformed json", func(t *testing.T) {
		_, err := NewFile(writeNodeFile(t, "not json"), testBase()).Fetch(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "file provisioner")
	})

	t.Run("valid json without a key", func(t *testing.T) {
		_, err := NewFile(writeNodeFile(t, `{"hostname":"x"}`), testBase()).Fetch(context.Background())
		require.ErrorIs(t, err, ErrMissingAuthKey)
	})

	t.Run("expired key", func(t *testing.T) {
		body := `{"authKey":"tskey-auth-old","expiry":"2020-01-01T00:00:00Z"}`
		_, err := NewFile(writeNodeFile(t, body), testBase()).Fetch(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expired")
	})
}

// configs/node.example.json is what operators copy, so it has to stay loadable.
func TestFileFetchAcceptsTheShippedExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "configs", "node.example.json"))
	require.NoError(t, err)

	var cfg NodeConfig
	require.NoError(t, json.Unmarshal(data, &cfg))
	assert.NotEmpty(t, cfg.AuthKey, "the example must show where the key goes")
	assert.NotContains(t, strings.ToLower(string(data)), "tskey-auth-1", "no real key may be committed")
}

func TestMockFetchCountsCallsAndCopies(t *testing.T) {
	base := testBase()
	base.AuthKey = MockAuthKey
	mock := NewMock(&base)

	assert.Equal(t, "mock", mock.Name())

	first, err := mock.Fetch(context.Background())
	require.NoError(t, err)
	second, err := mock.Fetch(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 2, mock.Calls)
	first.Hostname = "mutated"
	assert.Equal(t, "macbookpro", second.Hostname, "callers must not share the mock's config")
	assert.Equal(t, "macbookpro", base.Hostname)
}

func TestMockFetchReturnsInjectedError(t *testing.T) {
	sentinel := errors.New("boom")
	mock := &Mock{Err: sentinel}

	_, err := mock.Fetch(context.Background())
	assert.ErrorIs(t, err, sentinel)
	assert.Equal(t, 1, mock.Calls)
}

func TestBackendFetchIsNotImplemented(t *testing.T) {
	b := NewBackend("https://api.example.com", "stp2p-desktop")

	assert.Equal(t, "backend", b.Name())

	_, err := b.Fetch(context.Background())
	require.ErrorIs(t, err, ErrNotImplemented)
	assert.Contains(t, err.Error(), "backend_contract.md", "the error must point at the contract")
	assert.Contains(t, err.Error(), "manual", "and at the workaround")
}

func selectorConfig(kind config.ProvisionerKind) *config.Config {
	cfg := config.Defaults()
	cfg.Provisioner = kind
	cfg.Tailscale.Hostname = "macbookpro"
	return &cfg
}

func TestNewSelectsImplementation(t *testing.T) {
	cases := []struct {
		kind config.ProvisionerKind
		want string
	}{
		{config.ProvisionerManual, "manual"},
		{config.ProvisionerFile, "file"},
		{config.ProvisionerMock, "mock"},
		{config.ProvisionerBackend, "backend"},
	}

	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			cfg := selectorConfig(tc.kind)
			cfg.Provision.File.Path = "/tmp/node.json"

			p, err := New(cfg)
			require.NoError(t, err)
			assert.Equal(t, tc.want, p.Name())
		})
	}
}

func TestNewRejectsUnknownKind(t *testing.T) {
	_, err := New(selectorConfig("carrier-pigeon"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "carrier-pigeon")
}

// Staging a backend deployment before the server exists must be possible: the
// config validates, and only the call fails.
func TestBackendConfigValidatesButFetchFails(t *testing.T) {
	cfg := selectorConfig(config.ProvisionerBackend)
	require.NoError(t, cfg.Validate())

	p, err := New(cfg)
	require.NoError(t, err)

	_, err = p.Fetch(context.Background())
	assert.ErrorIs(t, err, ErrNotImplemented)
}

func TestNewManualCarriesTheConfiguredKey(t *testing.T) {
	cfg := selectorConfig(config.ProvisionerManual)
	cfg.Provision.Manual.AuthKey = "tskey-auth-example"

	p, err := New(cfg)
	require.NoError(t, err)

	node, err := p.Fetch(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "tskey-auth-example", node.AuthKey)
	assert.Equal(t, config.DefaultLoginServer, node.LoginServer)
}

// The mock key must never look like a real credential, or it will trip the secret
// scanner and confuse anyone reading a log.
func TestMockProvisionerYieldsAUsableNonCredential(t *testing.T) {
	p, err := New(selectorConfig(config.ProvisionerMock))
	require.NoError(t, err)

	node, err := p.Fetch(context.Background())
	require.NoError(t, err)
	assert.Equal(t, MockAuthKey, node.AuthKey)
	assert.NotContains(t, node.AuthKey, "tskey")
	require.NoError(t, node.Validate(), "the mock must satisfy validation so it can drive a real start")
}

func TestBaseNodeConfigProjectsGatewaySettings(t *testing.T) {
	cfg := config.Defaults()
	cfg.Mode = config.ModeGateway
	cfg.Tailscale.Hostname = "netgateway"
	cfg.Tailscale.AcceptDNS = true
	cfg.Tailscale.AdvertiseRoutes = []string{"172.24.0.0/16"}

	base := BaseNodeConfig(&cfg)

	assert.Equal(t, "netgateway", base.Hostname)
	assert.True(t, base.AcceptDNS)
	assert.Equal(t, []string{"172.24.0.0/16"}, base.AdvertiseRoutes)
	assert.Empty(t, base.AuthKey, "the credential is the provisioner's job, not the projection's")
}

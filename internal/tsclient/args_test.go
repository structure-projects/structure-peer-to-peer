package tsclient

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildUpArgs(t *testing.T) {
	cases := []struct {
		name string
		cfg  UpConfig
		want []string
	}{
		{
			name: "client",
			cfg: UpConfig{
				LoginServer:  "https://api.network.structured.cn",
				AuthKey:      "tskey-auth-example",
				Hostname:     "macbookpro",
				AcceptRoutes: true,
			},
			want: []string{
				"up",
				"--login-server=https://api.network.structured.cn",
				"--authkey=tskey-auth-example",
				"--hostname=macbookpro",
				"--accept-routes=true",
				"--accept-dns=false",
				"--timeout=1m0s",
			},
		},
		{
			name: "gateway advertises routes",
			cfg: UpConfig{
				LoginServer:     "https://api.network.structured.cn",
				AuthKey:         "tskey-auth-example",
				Hostname:        "netgateway",
				AcceptRoutes:    true,
				AdvertiseRoutes: []string{"172.24.0.0/16", "10.8.0.0/24"},
			},
			want: []string{
				"up",
				"--login-server=https://api.network.structured.cn",
				"--authkey=tskey-auth-example",
				"--hostname=netgateway",
				"--accept-routes=true",
				"--accept-dns=false",
				"--advertise-routes=172.24.0.0/16,10.8.0.0/24",
				"--timeout=1m0s",
			},
		},
		{
			name: "empty optionals are omitted",
			cfg:  UpConfig{},
			want: []string{"up", "--accept-routes=false", "--accept-dns=false", "--timeout=1m0s"},
		},
		{
			name: "reset precedes the timeout",
			cfg:  UpConfig{AcceptDNS: true, Reset: true},
			want: []string{"up", "--accept-routes=false", "--accept-dns=true", "--reset", "--timeout=1m0s"},
		},
		{
			name: "an explicit timeout overrides the default",
			cfg:  UpConfig{Timeout: 5 * time.Second},
			want: []string{"up", "--accept-routes=false", "--accept-dns=false", "--timeout=5s"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, BuildUpArgs(tc.cfg))
		})
	}
}

// accept-dns must always be explicit: inheriting the upstream default would let
// the control plane rewrite the host resolver behind the user's back.
func TestBuildUpArgsAlwaysSetsDNSAndRoutesExplicitly(t *testing.T) {
	args := BuildUpArgs(UpConfig{})

	assert.Contains(t, args, "--accept-dns=false")
	assert.Contains(t, args, "--accept-routes=false")
}

func TestRedactArgsHidesAuthKey(t *testing.T) {
	args := BuildUpArgs(UpConfig{AuthKey: "tskey-auth-secret", Hostname: "h"})

	redacted := redactArgs(args)
	assert.Contains(t, redacted, "--authkey=REDACTED")
	assert.Contains(t, redacted, "--hostname=h")
	for _, a := range redacted {
		assert.NotContains(t, a, "tskey-auth-secret")
	}
	assert.Contains(t, args, "--authkey=tskey-auth-secret", "redaction must not mutate the input")
}

func TestWithSocketPrefixesFlag(t *testing.T) {
	got := withSocket("/private/var/run/tailscale/tailscaled.sock", []string{"status", "--json"})

	require.Len(t, got, 3)
	assert.Equal(t, "--socket=/private/var/run/tailscale/tailscaled.sock", got[0])
	assert.Equal(t, []string{"status", "--json"}, got[1:])
}

func TestWithSocketAlwaysPrefixesFlag(t *testing.T) {
	// The flag is never omitted, even for an empty socket: the Client rejects that
	// case, so a silent fallback here could only hide the bug.
	assert.Equal(t, []string{"--socket=", "status"}, withSocket("", []string{"status"}))
}

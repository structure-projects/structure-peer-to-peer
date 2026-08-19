package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// noEnv isolates tests from the real process environment; noEnvFiles keeps them
// off /etc/tailscale/env.conf.
func noEnv(string) (string, bool) { return "", false }

func envFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

var noEnvFiles = []string{}

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(Options{EnvFiles: noEnvFiles, Lookup: noEnv})
	require.NoError(t, err)

	assert.Equal(t, APIVersion, cfg.APIVersion)
	assert.Equal(t, ModeClient, cfg.Mode)
	assert.Equal(t, ProvisionerManual, cfg.Provisioner)
	assert.Equal(t, DefaultLoginServer, cfg.Tailscale.LoginServer)
	assert.Equal(t, DefaultPort, cfg.Tailscale.Port)
	assert.True(t, cfg.Tailscale.AcceptRoutes)
	assert.False(t, cfg.Tailscale.AcceptDNS)
	assert.Empty(t, cfg.Tailscale.AdvertiseRoutes)
	assert.NotEmpty(t, cfg.Tailscale.Hostname, "empty hostname must fall back to os.Hostname()")
}

func TestLoadConfigFileOverridesDefaults(t *testing.T) {
	path := writeFile(t, "config.yaml", `
apiVersion: v1alpha1
mode: gateway
tailscale:
  loginServer: https://headscale.example.com
  port: 51820
  hostname: from-file
  acceptRoutes: false
  advertiseRoutes:
    - 172.24.0.0/16
`)

	cfg, err := Load(Options{ConfigFile: path, EnvFiles: noEnvFiles, Lookup: noEnv})
	require.NoError(t, err)

	assert.Equal(t, ModeGateway, cfg.Mode)
	assert.Equal(t, "https://headscale.example.com", cfg.Tailscale.LoginServer)
	assert.Equal(t, 51820, cfg.Tailscale.Port)
	assert.Equal(t, "from-file", cfg.Tailscale.Hostname)
	assert.False(t, cfg.Tailscale.AcceptRoutes)
	assert.Equal(t, []string{"172.24.0.0/16"}, cfg.Tailscale.AdvertiseRoutes)
}

func TestLoadMissingExplicitConfigFileIsAnError(t *testing.T) {
	_, err := Load(Options{
		ConfigFile: filepath.Join(t.TempDir(), "absent.yaml"),
		EnvFiles:   noEnvFiles,
		Lookup:     noEnv,
	})
	require.Error(t, err)
}

// The full precedence chain: defaults < config file < first env file <
// second env file < process env < flags.
func TestLoadPrecedence(t *testing.T) {
	cfgFile := writeFile(t, "config.yaml", `
apiVersion: v1alpha1
tailscale:
  hostname: from-file
  loginServer: https://from-file.example.com
  port: 1111
provision:
  manual:
    authKey: from-file
`)
	sysEnvFile := writeFile(t, "env.conf", `
# system layer
TAILSCALE_HOSTNAME=from-system-env-file
TAILSCALE_LOGIN_SERVER=https://from-system.example.com
TAILSCALE_PORT=2222
`)
	localEnvFile := writeFile(t, ".tailscale.env", `
export TAILSCALE_LOGIN_SERVER="https://from-local.example.com"
TAILSCALE_PORT=3333
`)

	cfg, err := Load(Options{
		ConfigFile: cfgFile,
		EnvFiles:   []string{sysEnvFile, localEnvFile},
		Lookup:     envFrom(map[string]string{"TAILSCALE_PORT": "4444"}),
		Flags:      Flags{Port: 5555},
	})
	require.NoError(t, err)

	assert.Equal(t, "from-system-env-file", cfg.Tailscale.Hostname, "env file beats config file")
	assert.Equal(t, "https://from-local.example.com", cfg.Tailscale.LoginServer, "later env file beats earlier one")
	assert.Equal(t, 5555, cfg.Tailscale.Port, "flag beats every other layer")
	assert.Equal(t, "from-file", cfg.Provision.Manual.AuthKey, "untouched keys survive higher layers")
}

func TestLoadEnvBeatsEnvFile(t *testing.T) {
	envFile := writeFile(t, "env.conf", "TAILSCALE_HOSTNAME=from-env-file\n")

	cfg, err := Load(Options{
		EnvFiles: []string{envFile},
		Lookup:   envFrom(map[string]string{"TAILSCALE_HOSTNAME": "from-process-env"}),
	})
	require.NoError(t, err)
	assert.Equal(t, "from-process-env", cfg.Tailscale.Hostname)
}

func TestLoadMissingEnvFilesAreSkipped(t *testing.T) {
	cfg, err := Load(Options{
		EnvFiles: []string{filepath.Join(t.TempDir(), "nope.conf")},
		Lookup:   noEnv,
	})
	require.NoError(t, err)
	assert.Equal(t, DefaultLoginServer, cfg.Tailscale.LoginServer)
}

func TestLoadCoercesEnvScalars(t *testing.T) {
	cfg, err := Load(Options{
		EnvFiles: noEnvFiles,
		Lookup: envFrom(map[string]string{
			"TAILSCALE_MODE":             "gateway",
			"TAILSCALE_PORT":             "41642",
			"TAILSCALE_ACCEPT_ROUTES":    "false",
			"TAILSCALE_ACCEPT_DNS":       "true",
			"TAILSCALE_USERSPACE":        "true",
			"TAILSCALE_ADVERTISE_ROUTES": "172.24.0.0/16, 10.8.0.0/24",
		}),
	})
	require.NoError(t, err)

	assert.Equal(t, ModeGateway, cfg.Mode)
	assert.Equal(t, 41642, cfg.Tailscale.Port)
	assert.False(t, cfg.Tailscale.AcceptRoutes)
	assert.True(t, cfg.Tailscale.AcceptDNS)
	assert.True(t, cfg.Tailscale.Userspace)
	assert.Equal(t, []string{"172.24.0.0/16", "10.8.0.0/24"}, cfg.Tailscale.AdvertiseRoutes)
}

func TestLoadFlagBoolsOnlyApplyWhenSet(t *testing.T) {
	off := false

	cfg, err := Load(Options{EnvFiles: noEnvFiles, Lookup: noEnv})
	require.NoError(t, err)
	assert.True(t, cfg.Tailscale.AcceptRoutes, "unset flag leaves the default alone")

	cfg, err = Load(Options{EnvFiles: noEnvFiles, Lookup: noEnv, Flags: Flags{AcceptRoutes: &off}})
	require.NoError(t, err)
	assert.False(t, cfg.Tailscale.AcceptRoutes)
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{"defaults are valid", nil, ""},
		{
			"gateway with routes is valid",
			func(c *Config) {
				c.Mode = ModeGateway
				c.Tailscale.AdvertiseRoutes = []string{"172.24.0.0/16"}
			},
			"",
		},
		{
			"gateway needs routes",
			func(c *Config) { c.Mode = ModeGateway },
			"required when mode is \"gateway\"",
		},
		{
			"client must not advertise routes",
			func(c *Config) { c.Tailscale.AdvertiseRoutes = []string{"172.24.0.0/16"} },
			"must be empty when mode is \"client\"",
		},
		{
			"unknown mode",
			func(c *Config) { c.Mode = "relay" },
			"mode: got \"relay\"",
		},
		{
			"unknown provisioner",
			func(c *Config) { c.Provisioner = "carrier-pigeon" },
			"unknown kind",
		},
		{
			"file provisioner needs a path",
			func(c *Config) { c.Provisioner = ProvisionerFile },
			"provision.file.path",
		},
		{
			"backend provisioner validates with empty settings",
			func(c *Config) { c.Provisioner = ProvisionerBackend },
			"",
		},
		{
			"malformed route",
			func(c *Config) {
				c.Mode = ModeGateway
				c.Tailscale.AdvertiseRoutes = []string{"172.24.0.0"}
			},
			"is not a CIDR",
		},
		{
			"empty login server",
			func(c *Config) { c.Tailscale.LoginServer = "" },
			"tailscale.loginServer: required",
		},
		{
			"plaintext login server",
			func(c *Config) { c.Tailscale.LoginServer = "http://headscale.example.com" },
			"https is required",
		},
		{
			"plaintext loopback login server is allowed",
			func(c *Config) { c.Tailscale.LoginServer = "http://localhost:8080" },
			"",
		},
		{
			"relative login server",
			func(c *Config) { c.Tailscale.LoginServer = "headscale.example.com" },
			"not an absolute URL",
		},
		{
			"port out of range",
			func(c *Config) { c.Tailscale.Port = 70000 },
			"out of range",
		},
		{
			"wrong api version",
			func(c *Config) { c.APIVersion = "v1" },
			"apiVersion",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Defaults()
			cfg.Tailscale.Hostname = "h"
			if tc.mutate != nil {
				tc.mutate(&cfg)
			}

			err := cfg.Validate()
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}

}

func TestValidateReportsEveryProblemAtOnce(t *testing.T) {
	cfg := Defaults()
	cfg.Mode = ModeGateway
	cfg.Tailscale.LoginServer = ""
	cfg.Tailscale.Port = 0

	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tailscale.loginServer")
	assert.Contains(t, err.Error(), "tailscale.port")
	assert.Contains(t, err.Error(), "advertiseRoutes")
}

func TestReadEnvFileParsing(t *testing.T) {
	path := writeFile(t, "env.conf", `
# a comment
   # indented comment

export TAILSCALE_HOSTNAME="quoted"
TAILSCALE_AUTHKEY='single-quoted'
  TAILSCALE_LOGIN_SERVER = https://spaced.example.com
malformed-line-without-equals
`)

	vals, err := readEnvFile(path)
	require.NoError(t, err)

	assert.Equal(t, "quoted", vals["TAILSCALE_HOSTNAME"])
	assert.Equal(t, "single-quoted", vals["TAILSCALE_AUTHKEY"])
	assert.Equal(t, "https://spaced.example.com", vals["TAILSCALE_LOGIN_SERVER"])
	assert.NotContains(t, vals, "malformed-line-without-equals")
}

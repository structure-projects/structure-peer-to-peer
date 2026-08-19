package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Default env-file layers, in increasing priority. These two paths are
// inherited from the reference shell implementation so an existing host keeps
// working unchanged.
var DefaultEnvFiles = []string{"/etc/tailscale/env.conf", "./.tailscale.env"}

// envToKey maps the TAILSCALE_* environment contract onto config keys. It is
// also the schema for the env-file layers.
var envToKey = map[string]string{
	"TAILSCALE_MODE":              "mode",
	"TAILSCALE_PROVISIONER":       "provisioner",
	"TAILSCALE_VERSION":           "tailscale.version",
	"TAILSCALE_LOGIN_SERVER":      "tailscale.loginServer",
	"TAILSCALE_PORT":              "tailscale.port",
	"TAILSCALE_HOSTNAME":          "tailscale.hostname",
	"TAILSCALE_ACCEPT_ROUTES":     "tailscale.acceptRoutes",
	"TAILSCALE_ACCEPT_DNS":        "tailscale.acceptDns",
	"TAILSCALE_ADVERTISE_ROUTES":  "tailscale.advertiseRoutes",
	"TAILSCALE_USERSPACE":         "tailscale.userspace",
	"TAILSCALE_STATE_DIR":         "paths.stateDir",
	"TAILSCALE_RUN_DIR":           "paths.runDir",
	"TAILSCALE_LOG_FILE":          "paths.logFile",
	"TAILSCALE_AUTHKEY":           "provision.manual.authKey",
	"TAILSCALE_NODE_CONFIG":       "provision.file.path",
	"TAILSCALE_BACKEND_URL":       "provision.backend.baseUrl",
	"TAILSCALE_BACKEND_CLIENT_ID": "provision.backend.clientId",
}

// listKeys hold comma-separated values in the env/env-file layers.
var listKeys = map[string]bool{"tailscale.advertiseRoutes": true}

// Flags carries the CLI layer, which wins over everything else. Pointer and
// empty-string fields mean "not set", so an unspecified flag never clobbers a
// lower layer.
type Flags struct {
	Mode            string
	Provisioner     string
	LoginServer     string
	Hostname        string
	AuthKey         string
	NodeConfigPath  string
	StateDir        string
	RunDir          string
	LogFile         string
	AdvertiseRoutes []string
	Port            int
	AcceptRoutes    *bool
	AcceptDNS       *bool
	Userspace       *bool
}

// Options controls where Load reads from. The zero value uses the default file
// search paths, the default env files and the real process environment.
type Options struct {
	// ConfigFile, when set, is read instead of searching the default locations
	// and its absence is an error.
	ConfigFile string
	// EnvFiles overrides DefaultEnvFiles. Missing files are skipped.
	EnvFiles []string
	// Lookup overrides os.LookupEnv; present for tests.
	Lookup func(string) (string, bool)
	Flags  Flags
}

// Load merges every configuration layer and validates the result. Precedence,
// lowest to highest: defaults, config file, /etc/tailscale/env.conf,
// ./.tailscale.env, TAILSCALE_* environment, CLI flags.
func Load(opts Options) (*Config, error) {
	v := viper.New()
	applyDefaults(v)

	if err := readConfigFile(v, opts.ConfigFile); err != nil {
		return nil, err
	}

	envFiles := opts.EnvFiles
	if envFiles == nil {
		envFiles = DefaultEnvFiles
	}
	for _, f := range envFiles {
		vals, err := readEnvFile(f)
		if err != nil {
			return nil, err
		}
		applyEnvMap(v, func(k string) (string, bool) {
			val, ok := vals[k]
			return val, ok
		})
	}

	lookup := opts.Lookup
	if lookup == nil {
		lookup = os.LookupEnv
	}
	applyEnvMap(v, lookup)

	applyFlags(v, opts.Flags)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("config: decode: %w", err)
	}

	if cfg.Tailscale.Hostname == "" {
		host, err := os.Hostname()
		if err != nil {
			return nil, fmt.Errorf("config: resolve hostname: %w", err)
		}
		cfg.Tailscale.Hostname = host
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config: invalid: %w", err)
	}
	return &cfg, nil
}

func applyDefaults(v *viper.Viper) {
	d := Defaults()
	v.SetDefault("apiVersion", d.APIVersion)
	v.SetDefault("mode", string(d.Mode))
	v.SetDefault("provisioner", string(d.Provisioner))
	v.SetDefault("tailscale.version", d.Tailscale.Version)
	v.SetDefault("tailscale.loginServer", d.Tailscale.LoginServer)
	v.SetDefault("tailscale.port", d.Tailscale.Port)
	v.SetDefault("tailscale.hostname", d.Tailscale.Hostname)
	v.SetDefault("tailscale.acceptRoutes", d.Tailscale.AcceptRoutes)
	v.SetDefault("tailscale.acceptDns", d.Tailscale.AcceptDNS)
	v.SetDefault("tailscale.advertiseRoutes", d.Tailscale.AdvertiseRoutes)
	v.SetDefault("tailscale.userspace", d.Tailscale.Userspace)
}

func readConfigFile(v *viper.Viper, explicit string) error {
	if explicit != "" {
		v.SetConfigFile(explicit)
		if err := v.ReadInConfig(); err != nil {
			return fmt.Errorf("config: read %s: %w", explicit, err)
		}
		return nil
	}

	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath("./configs")
	v.AddConfigPath(".")
	v.AddConfigPath("/etc/stp2p")

	var notFound viper.ConfigFileNotFoundError
	if err := v.ReadInConfig(); err != nil && !errors.As(err, &notFound) {
		return fmt.Errorf("config: read: %w", err)
	}
	return nil
}

// readEnvFile parses a shell-style KEY=VALUE file. A missing file is not an
// error: both default locations are optional.
func readEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("config: open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }() // read-only; a close error changes nothing

	vals := map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		vals[strings.TrimSpace(key)] = unquote(strings.TrimSpace(val))
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	return vals, nil
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func applyEnvMap(v *viper.Viper, lookup func(string) (string, bool)) {
	for env, key := range envToKey {
		raw, ok := lookup(env)
		if !ok || raw == "" {
			continue
		}
		if listKeys[key] {
			v.Set(key, splitList(raw))
			continue
		}
		v.Set(key, raw)
	}
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func applyFlags(v *viper.Viper, f Flags) {
	setIfNotEmpty(v, "mode", f.Mode)
	setIfNotEmpty(v, "provisioner", f.Provisioner)
	setIfNotEmpty(v, "tailscale.loginServer", f.LoginServer)
	setIfNotEmpty(v, "tailscale.hostname", f.Hostname)
	setIfNotEmpty(v, "provision.manual.authKey", f.AuthKey)
	setIfNotEmpty(v, "provision.file.path", f.NodeConfigPath)
	setIfNotEmpty(v, "paths.stateDir", f.StateDir)
	setIfNotEmpty(v, "paths.runDir", f.RunDir)
	setIfNotEmpty(v, "paths.logFile", f.LogFile)

	if len(f.AdvertiseRoutes) > 0 {
		v.Set("tailscale.advertiseRoutes", f.AdvertiseRoutes)
	}
	if f.Port != 0 {
		v.Set("tailscale.port", f.Port)
	}
	if f.AcceptRoutes != nil {
		v.Set("tailscale.acceptRoutes", *f.AcceptRoutes)
	}
	if f.AcceptDNS != nil {
		v.Set("tailscale.acceptDns", *f.AcceptDNS)
	}
	if f.Userspace != nil {
		v.Set("tailscale.userspace", *f.Userspace)
	}
}

func setIfNotEmpty(v *viper.Viper, key, val string) {
	if val != "" {
		v.Set(key, val)
	}
}

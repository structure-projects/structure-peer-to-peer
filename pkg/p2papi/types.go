package p2papi

// Status is a snapshot of the node, combining what the supervisor knows about the
// local daemon with what the control plane reports about the tailnet.
//
// Field names are lowerCamelCase because the primary consumers are JSON clients,
// not Go callers.
type Status struct {
	Mode        string `json:"mode"`
	LoginServer string `json:"loginServer"`

	// DaemonRunning and BackendState answer different questions, and both are
	// needed: the daemon can be up while the node is unauthenticated.
	DaemonRunning bool   `json:"daemonRunning"`
	PID           int    `json:"pid,omitempty"`
	Socket        string `json:"socket"`
	BackendState  string `json:"backendState"`
	Connected     bool   `json:"connected"`

	Hostname         string   `json:"hostname,omitempty"`
	DNSName          string   `json:"dnsName,omitempty"`
	IPv4             string   `json:"ipv4,omitempty"`
	MagicDNSSuffix   string   `json:"magicDnsSuffix,omitempty"`
	AdvertisedRoutes []string `json:"advertisedRoutes,omitempty"`
	TailscaleVersion string   `json:"tailscaleVersion,omitempty"`
	Health           []string `json:"health,omitempty"`
	Peers            []Peer   `json:"peers,omitempty"`
}

// Peer is another node in the tailnet, reduced to what a UI or an operator needs.
type Peer struct {
	Hostname string   `json:"hostname"`
	DNSName  string   `json:"dnsName,omitempty"`
	IPv4     string   `json:"ipv4,omitempty"`
	OS       string   `json:"os,omitempty"`
	Online   bool     `json:"online"`
	Routes   []string `json:"routes,omitempty"`
	ExitNode bool     `json:"exitNode,omitempty"`
}

// Diagnostics is everything needed to explain a failure without shell access to
// the machine. It is deliberately verbose, and it never contains the auth key.
type Diagnostics struct {
	ClientVersion string `json:"clientVersion"`
	Platform      string `json:"platform"`
	Privileged    bool   `json:"privileged"`

	Mode        string `json:"mode"`
	Provisioner string `json:"provisioner"`
	LoginServer string `json:"loginServer"`

	Paths    Paths    `json:"paths"`
	Binaries []Binary `json:"binaries"`
	Daemon   Daemon   `json:"daemon"`

	Status *Status `json:"status,omitempty"`
	// Problems lists what is wrong in plain language. Empty means nothing obvious
	// is broken, which is itself a useful result.
	Problems []string `json:"problems,omitempty"`
}

// Paths are the resolved platform locations, already rewritten for the host OS.
type Paths struct {
	StateDir      string `json:"stateDir"`
	StateFile     string `json:"stateFile"`
	RunDir        string `json:"runDir"`
	Socket        string `json:"socket"`
	PidFile       string `json:"pidFile"`
	LogFile       string `json:"logFile"`
	LegacySymlink string `json:"legacySymlink"`
}

// Binary reports where a bundled executable was found, or why it was not.
type Binary struct {
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Found bool   `json:"found"`
	Error string `json:"error,omitempty"`
}

// Daemon is the local process view, independent of the control plane.
type Daemon struct {
	Running         bool   `json:"running"`
	PID             int    `json:"pid,omitempty"`
	SocketExists    bool   `json:"socketExists"`
	LegacySymlinkOK bool   `json:"legacySymlinkOk"`
	LegacySymlink   string `json:"legacySymlinkTarget,omitempty"`
}

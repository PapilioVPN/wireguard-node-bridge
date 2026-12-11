package contract

import "net/netip"

// StartRequest describes the interface, initial peers, and a lease in seconds.
type StartRequest struct {
	Config           Config   `json:"config"`
	Peers            []Peer   `json:"peers,omitempty"`
	KeepAliveSeconds uint32   `json:"keep_alive_seconds,omitempty"`
	Routing          *Routing `json:"routing,omitempty"`
}

// Config configures a native WireGuard interface. A nil MTU uses the kernel default.
type Config struct {
	Name         string         `json:"interface_name,omitempty"`
	PrivateKey   string         `json:"private_key"`
	PresharedKey string         `json:"preshared_key,omitempty"`
	ListenPort   uint16         `json:"listen_port,omitempty"`
	MTU          *uint16        `json:"mtu,omitempty"`
	Addresses    []netip.Prefix `json:"addresses,omitempty"`
}

// Peer identifies a startup peer for this interface.
type Peer struct {
	ID         string         `json:"id"`
	PublicKey  string         `json:"public_key"`
	AllowedIPs []netip.Prefix `json:"allowed_ips"`
}

// Info describes the observed interface and execution. Started is not a handshake.
type Info struct {
	Started               bool     `json:"started"`
	NodeVersion           string   `json:"node_version"`
	WireGuardToolsVersion string   `json:"wireguard_tools_version,omitempty"`
	ExecutionID           string   `json:"execution_id,omitempty"`
	Interface             string   `json:"interface_name,omitempty"`
	Index                 int      `json:"interface_index,omitempty"`
	Routing               *Routing `json:"routing,omitempty"`
}

// StartResult indicates whether the request reused an execution or started one.
type StartResult struct {
	Info
	Attached      bool     `json:"attached"`
	ExcludedPeers []string `json:"excluded_peers,omitempty"`
}

// Error carries a transport-independent Node failure code.
type Error struct {
	Code string
}

func (e *Error) Error() string { return "WireGuard Node: " + e.Code }

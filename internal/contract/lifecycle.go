package contract

import (
	"fmt"
	"net/netip"
)

// StartRequest describes the managed interface and its initial peer snapshot.
type StartRequest struct {
	Interface        string         `json:"interface"`
	PrivateKey       string         `json:"private_key"`
	ListenPort       uint16         `json:"listen_port"`
	Addresses        []netip.Prefix `json:"addresses"`
	MTU              uint16         `json:"mtu,omitempty"`
	Peers            []Peer         `json:"peers,omitempty"`
	KeepAliveSeconds uint32         `json:"keep_alive_seconds,omitempty"`
}

// Peer configures one initial WireGuard account by its public key.
type Peer struct {
	PublicKey    string         `json:"public_key"`
	PresharedKey string         `json:"preshared_key,omitempty"`
	AllowedIPs   []netip.Prefix `json:"allowed_ips"`
}

// Status identifies a management generation and its observed link state.
type Status struct {
	State       string `json:"state"`
	NodeVersion string `json:"node_version"`
	Interface   string `json:"interface,omitempty"`
	Index       int    `json:"index,omitempty"`
	ExecutionID string `json:"execution_id,omitempty"`
	ListenPort  uint16 `json:"listen_port,omitempty"`
}

// Error is a stable Node error code, independent of the wire transport.
type Error struct {
	Code string
}

func (e *Error) Error() string { return fmt.Sprintf("WireGuard Node: %s", e.Code) }

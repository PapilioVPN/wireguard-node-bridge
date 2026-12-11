package contract

import "net/netip"

type Validation struct {
	InterfaceName string   `json:"interface_name"`
	ListenPort    uint16   `json:"listen_port"`
	PublicKey     string   `json:"public_key"`
	EligiblePeers int      `json:"eligible_peers"`
	ExcludedPeers []string `json:"excluded_peers,omitempty"`
}

type InterfaceConfiguration struct {
	PublicKey    string         `json:"public_key"`
	ListenPort   uint16         `json:"listen_port"`
	MTU          uint32         `json:"mtu"`
	FirewallMark uint32         `json:"firewall_mark"`
	Addresses    []netip.Prefix `json:"addresses"`
}

type PeerPageRequest struct {
	After string `json:"after,omitempty"`
	Limit uint32 `json:"limit,omitempty"`
}

type PeerObservation struct {
	PeerActivity
	PublicKey           string         `json:"public_key"`
	AllowedIPs          []netip.Prefix `json:"allowed_ips"`
	AllowedIPsTruncated bool           `json:"allowed_ips_truncated,omitempty"`
	EndpointPort        uint16         `json:"endpoint_port,omitempty"`
	NativeTraffic       Traffic        `json:"native_traffic"`
}

type PeerPage struct {
	Peers            []PeerObservation `json:"peers"`
	NextAfter        string            `json:"next_after,omitempty"`
	ObservedUnixNano int64             `json:"observed_unix_nano"`
}

package contract

import "net/netip"

// Routing configures an opt-in IPv4 forwarding path. Leave EgressInterface
// empty to use the main IPv4 default route. A nil Policy uses host routes.
type Routing struct {
	EgressInterface string       `json:"egress_interface,omitempty"`
	Masquerade      bool         `json:"masquerade,omitempty"`
	Policy          *PolicyRoute `json:"policy,omitempty"`
}

// PolicyRoute reserves a dedicated table and rule priority. A zero Gateway
// means the egress destination is on-link.
type PolicyRoute struct {
	Table    uint32     `json:"table"`
	Priority uint32     `json:"priority"`
	Gateway  netip.Addr `json:"gateway,omitzero"`
}

package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

// Validation reports defaults and eligible or excluded peers for a fresh Start.
type Validation = contract.Validation

// InterfaceConfiguration contains effective public kernel settings only.
type InterfaceConfiguration = contract.InterfaceConfiguration

// PeerPageRequest optionally sets the exclusive ID cursor and the page size.
// A zero limit selects 128. The maximum is 256.
type PeerPageRequest = contract.PeerPageRequest

// PeerObservation is an observed managed peer with native byte counters.
type PeerObservation = contract.PeerObservation

// PeerPage contains a page from a recent sample. A change in ObservedUnixNano
// means the pages no longer come from the same observation.
type PeerPage = contract.PeerPage

// ValidateConfig checks a fresh Start request without making native changes.
// It does not check whether external resources or ports are available.
func (c *Client) ValidateConfig(ctx context.Context, req StartRequest) (Validation, error) {
	return c.api.ValidateConfig(ctx, req)
}

// InspectInterface reads effective public configuration from the owned link.
func (c *Client) InspectInterface(ctx context.Context, id string) (InterfaceConfiguration, error) {
	return c.api.InspectInterface(ctx, id)
}

// ListPeers reads recent native observations of managed peers in ID order.
// It does not reset counters or import peers added outside the daemon.
func (c *Client) ListPeers(ctx context.Context, id string, req PeerPageRequest) (PeerPage, error) {
	return c.api.ListPeers(ctx, id, req)
}

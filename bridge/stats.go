package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

type Traffic = contract.Traffic

// InterfaceTraffic returns interface byte deltas. When reset is true, the
// returned counters are sampled before the baseline advances.
func (c *Client) InterfaceTraffic(ctx context.Context, id string, reset bool) (Traffic, error) {
	return c.api.InterfaceTraffic(ctx, id, reset)
}

// PeerUsage reports unconsumed bytes for an active or retired peer identity.
type PeerUsage = contract.PeerUsage

// PeerActivity describes the most recent sampled activity for an active peer.
type PeerActivity = contract.PeerActivity

// PeerTraffic reads unconsumed traffic. An empty peer ID selects all peers,
// including retired ones. Reset consumes only the returned counters.
func (c *Client) PeerTraffic(ctx context.Context, id, peerID string, reset bool) ([]PeerUsage, error) {
	return c.api.PeerTraffic(ctx, id, peerID, reset)
}

// PeerActivity reports whether the peer's counters grew in the last 45 seconds.
// A missing peer returns an offline result without an endpoint.
func (c *Client) PeerActivity(ctx context.Context, id, peerID string) (PeerActivity, error) {
	return c.api.PeerActivity(ctx, id, peerID)
}

// RuntimeStats contains process-scoped Go counters and execution uptime.
type RuntimeStats = contract.RuntimeStats

// RuntimeStats reads the Node process's Go runtime metrics while the owned
// interface for the execution exists. Only uptime is scoped to the interface.
func (c *Client) RuntimeStats(ctx context.Context, id string) (RuntimeStats, error) {
	return c.api.RuntimeStats(ctx, id)
}

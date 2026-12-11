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

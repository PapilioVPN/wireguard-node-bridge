package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

// EgressResult is a reachability sample. Any HTTP response counts as
// reachable, with its status reported separately. An unreachable sample has
// no HTTP status. ElapsedNanoseconds includes connection and response headers.
type EgressResult = contract.EgressResult

// ProbeEgress sends HEAD to the daemon's configured target on its selected
// device. This is not a measurement of forwarding or of another peer's path.
func (c *Client) ProbeEgress(ctx context.Context, id string) (EgressResult, error) {
	return c.api.ProbeEgress(ctx, id)
}

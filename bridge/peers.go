package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

type SyncResult = contract.SyncResult

// SyncPeers reconciles the complete managed peer roster for executionID.
// An empty slice explicitly removes all managed peers.
func (c *Client) SyncPeers(ctx context.Context, executionID string, peers []Peer) (SyncResult, error) {
	return c.api.SyncPeers(ctx, executionID, peers)
}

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

type PeerChange = contract.PeerChange

// UpdatePeer applies one targeted change to the named execution.
func (c *Client) UpdatePeer(ctx context.Context, executionID string, change PeerChange) (SyncResult, error) {
	return c.UpdatePeers(ctx, executionID, []PeerChange{change})
}

// UpdatePeers applies a batch without removing unrelated peers.
func (c *Client) UpdatePeers(ctx context.Context, executionID string, changes []PeerChange) (SyncResult, error) {
	return c.api.UpdatePeers(ctx, executionID, changes)
}

// UpdatePeersChunked sends a single targeted batch in bounded parts. The
// caller must not modify the supplied slices until this call returns.
func (c *Client) UpdatePeersChunked(ctx context.Context, executionID string, chunks [][]PeerChange) (SyncResult, error) {
	if len(chunks) == 0 || len(chunks) > contract.MaxChunks {
		return SyncResult{}, &contract.Error{Code: "invalid_config"}
	}
	return c.api.UpdatePeersChunked(ctx, executionID, chunks)
}

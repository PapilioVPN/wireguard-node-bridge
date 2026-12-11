package grpcapi

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func (c *Client) SyncPeers(ctx context.Context, id string, input []contract.Peer) (contract.SyncResult, error) {
	out, err := c.rpc.SyncPeers(ctx, &nodev1.SyncPeersRequest{
		ExecutionId: id, Roster: &nodev1.PeerRoster{Peers: encodePeers(input)},
	})
	if err != nil {
		return contract.SyncResult{}, wireError(err)
	}
	return decodeResult(out), nil
}

func decodeResult(out *nodev1.SyncResult) contract.SyncResult {
	return contract.SyncResult{Added: out.GetAdded(), Updated: out.GetUpdated(), Removed: out.GetRemoved(),
		ExcludedPeers: out.GetExcludedPeers()}
}

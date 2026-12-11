package grpcapi

import (
	"context"
	"errors"
	"io"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func (c *Client) UpdatePeers(ctx context.Context, id string, changes []contract.PeerChange) (contract.SyncResult, error) {
	out, err := c.rpc.UpdatePeers(ctx, &nodev1.UpdatePeersRequest{
		ExecutionId: id, Changes: encodeChanges(changes),
	})
	if err != nil {
		return contract.SyncResult{}, wireError(err)
	}
	return decodeResult(out), nil
}

func (c *Client) UpdatePeersChunked(ctx context.Context, id string, chunks [][]contract.PeerChange) (contract.SyncResult, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.rpc.UpdatePeersChunked(ctx)
	if err != nil {
		return contract.SyncResult{}, wireError(err)
	}
	for i, changes := range chunks {
		err := stream.Send(&nodev1.UpdatePeersChunk{ExecutionId: id, Index: uint32(i),
			Last: i == len(chunks)-1, Changes: encodeChanges(changes)})
		if errors.Is(err, io.EOF) {
			break // the final RPC status is obtained by CloseAndRecv
		}
		if err != nil {
			return contract.SyncResult{}, wireError(err)
		}
	}
	out, err := stream.CloseAndRecv()
	if err != nil {
		return contract.SyncResult{}, wireError(err)
	}
	return decodeResult(out), nil
}

func encodeChanges(input []contract.PeerChange) []*nodev1.PeerChange {
	out := make([]*nodev1.PeerChange, len(input))
	for i, change := range input {
		out[i] = &nodev1.PeerChange{Peer: encodePeer(change.Peer), Remove: change.Remove}
	}
	return out
}

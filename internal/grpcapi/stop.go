package grpcapi

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func (c *Client) Stop(ctx context.Context, id string) error {
	_, err := c.rpc.Stop(ctx, &nodev1.StopRequest{ExecutionId: id})
	if err != nil {
		return wireError(err)
	}
	return nil
}

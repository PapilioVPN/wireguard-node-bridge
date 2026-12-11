package grpcapi

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func (c *Client) InterfaceTraffic(ctx context.Context, id string, reset bool) (contract.Traffic, error) {
	result, err := c.rpc.GetInterfaceTraffic(ctx, &nodev1.InterfaceTrafficRequest{ExecutionId: id, ResetBaseline: reset})
	if err != nil {
		return contract.Traffic{}, wireError(err)
	}
	return contract.Traffic{UplinkBytes: result.GetUplinkBytes(), DownlinkBytes: result.GetDownlinkBytes()}, nil
}

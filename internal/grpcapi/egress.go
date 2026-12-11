package grpcapi

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
)

func (c *Client) ProbeEgress(ctx context.Context, id string) (contract.EgressResult, error) {
	out, err := c.rpc.ProbeEgress(ctx, &nodev1.EgressRequest{ExecutionId: id})
	if err != nil {
		return contract.EgressResult{}, wireError(err)
	}
	return contract.EgressResult{Device: out.GetDevice(), Reachable: out.GetReachable(), HTTPStatus: int(out.GetHttpStatus()),
		ElapsedNanoseconds: out.GetElapsedNanoseconds(), ObservedUnix: out.GetObservedUnix()}, nil
}

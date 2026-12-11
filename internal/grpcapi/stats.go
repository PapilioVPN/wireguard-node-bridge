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

func (c *Client) PeerTraffic(ctx context.Context, id, peerID string, reset bool) ([]contract.PeerUsage, error) {
	result, err := c.rpc.GetPeerTraffic(ctx, &nodev1.PeerTrafficRequest{ExecutionId: id, PeerId: peerID, ResetBaseline: reset})
	if err != nil {
		return nil, wireError(err)
	}
	return decodeUsage(result.GetRows()), nil
}

func (c *Client) DrainPeerTraffic(ctx context.Context, id string, limit uint32) (contract.DrainResult, error) {
	out, err := c.rpc.DrainPeerTraffic(ctx, &nodev1.PeerTrafficDrainRequest{ExecutionId: id, Limit: limit})
	if err != nil {
		return contract.DrainResult{}, wireError(err)
	}
	return contract.DrainResult{Rows: decodeUsage(out.GetRows()), More: out.GetMore()}, nil
}

func decodeUsage(wire []*nodev1.PeerUsage) []contract.PeerUsage {
	rows := make([]contract.PeerUsage, 0, len(wire))
	for _, u := range wire {
		rows = append(rows, contract.PeerUsage{ID: u.GetId(), PublicKey: u.GetPublicKey(), Retired: u.GetRetired(),
			Traffic: contract.Traffic{UplinkBytes: u.GetTraffic().GetUplinkBytes(), DownlinkBytes: u.GetTraffic().GetDownlinkBytes()}})
	}
	return rows
}

func (c *Client) PeerActivity(ctx context.Context, id, peerID string) (contract.PeerActivity, error) {
	result, err := c.rpc.GetPeerActivity(ctx, &nodev1.PeerActivityRequest{ExecutionId: id, PeerId: peerID})
	if err != nil {
		return contract.PeerActivity{}, wireError(err)
	}
	return decodeActivity(result), nil
}

func decodeActivity(result *nodev1.PeerActivityResult) contract.PeerActivity {
	return contract.PeerActivity{ID: result.GetId(), Online: result.GetOnline(), EndpointIP: result.GetEndpointIp(),
		LastActiveUnix: result.GetLastActiveUnix(), LastHandshakeUnix: result.GetLastHandshakeUnix()}
}

func (c *Client) RuntimeStats(ctx context.Context, id string) (contract.RuntimeStats, error) {
	out, err := c.rpc.GetRuntimeStats(ctx, &nodev1.RuntimeStatsRequest{ExecutionId: id})
	if err != nil {
		return contract.RuntimeStats{}, wireError(err)
	}
	return contract.RuntimeStats{
		Goroutines: out.GetGoroutines(), GCCycles: out.GetGcCycles(), AllocBytes: out.GetAllocBytes(), TotalAllocBytes: out.GetTotalAllocBytes(),
		SysBytes: out.GetSysBytes(), Mallocs: out.GetMallocs(), Frees: out.GetFrees(), LiveObjects: out.GetLiveObjects(),
		PauseTotalNS: out.GetPauseTotalNs(), UptimeSeconds: out.GetUptimeSeconds(),
	}, nil
}

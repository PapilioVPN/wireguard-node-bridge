package grpcapi

import (
	"context"
	"errors"
	"net/netip"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Client struct{ rpc nodev1.NodeClient }

func New(conn *grpc.ClientConn) (*Client, error) {
	if conn == nil {
		return nil, errors.New("gRPC connection is required")
	}
	return &Client{rpc: nodev1.NewNodeClient(conn)}, nil
}

func (c *Client) Start(ctx context.Context, req contract.StartRequest) (contract.StartResult, error) {
	out, err := c.rpc.Start(ctx, startRequest(req))
	if err != nil {
		return contract.StartResult{}, wireError(err)
	}
	observed, err := info(out.GetInfo())
	if err != nil {
		return contract.StartResult{}, err
	}
	return contract.StartResult{Info: observed, Attached: out.GetAttached(),
		ExcludedPeers: out.GetExcludedPeers()}, nil
}

func (c *Client) Info(ctx context.Context) (contract.Info, error) {
	out, err := c.rpc.GetInfo(ctx, &nodev1.Empty{})
	if err != nil {
		return contract.Info{}, wireError(err)
	}
	return info(out)
}

func startRequest(in contract.StartRequest) *nodev1.StartRequest {
	config := &nodev1.InterfaceConfig{InterfaceName: in.Config.Name, PrivateKey: in.Config.PrivateKey,
		PresharedKey: in.Config.PresharedKey, ListenPort: uint32(in.Config.ListenPort),
		Addresses: prefixes(in.Config.Addresses)}
	if in.Config.MTU != nil {
		mtu := uint32(*in.Config.MTU)
		config.Mtu = &mtu
	}
	return &nodev1.StartRequest{Config: config, KeepAliveSeconds: in.KeepAliveSeconds, Peers: encodePeers(in.Peers), Routing: encodeRouting(in.Routing)}
}

func encodePeers(in []contract.Peer) []*nodev1.Peer {
	out := make([]*nodev1.Peer, 0, len(in))
	for _, p := range in {
		out = append(out, encodePeer(p))
	}
	return out
}

func encodePeer(p contract.Peer) *nodev1.Peer {
	return &nodev1.Peer{Id: p.ID, PublicKey: p.PublicKey, AllowedIps: prefixes(p.AllowedIPs)}
}

func prefixes(values []netip.Prefix) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = value.String()
	}
	return out
}

func info(out *nodev1.Info) (contract.Info, error) {
	routing, err := decodeRouting(out.GetRouting())
	if err != nil {
		return contract.Info{}, err
	}
	return contract.Info{Started: out.GetStarted(), NodeVersion: out.GetNodeVersion(), ExecutionID: out.GetExecutionId(),
		Interface: out.GetInterfaceName(), Index: int(out.GetInterfaceIndex()), WireGuardToolsVersion: out.GetWireguardToolsVersion(), Routing: routing}, nil
}

func wireError(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.Canceled:
		return context.Canceled
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	case codes.ResourceExhausted:
		if st.Message() == "log_lag" || st.Message() == "egress_probe_busy" {
			return &contract.Error{Code: st.Message()}
		}
		return &contract.Error{Code: "request_too_large"}
	}
	switch st.Message() {
	case "invalid_config", "stale_execution", "egress_probe_disabled", "routing_conflict", "ipv4_forwarding_disabled", "routing_failed", "interface_not_started", "peer_sync_failed", "peer_sample_failed", "peer_traffic_drain_required", "peer_state_unknown", "stop_failed", "interface_occupied", "node_closed", "native_error", "start_failed", "recovery_failed":
		return &contract.Error{Code: st.Message()}
	default:
		return err
	}
}

package grpcapi

import (
	"context"
	"errors"
	"math"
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

func (c *Client) Start(ctx context.Context, req contract.StartRequest) (contract.Status, error) {
	return result(c.rpc.Start(ctx, request(req)))
}

func (c *Client) Status(ctx context.Context) (contract.Status, error) {
	return result(c.rpc.GetStatus(ctx, &nodev1.Empty{}))
}

func (c *Client) Stop(ctx context.Context, id string) error {
	_, err := c.rpc.Stop(ctx, &nodev1.StopRequest{ExecutionId: id})
	return wireError(err)
}

func (c *Client) ValidateConfig(ctx context.Context, req contract.StartRequest) error {
	_, err := c.rpc.ValidateConfig(ctx, request(req))
	return wireError(err)
}

func request(in contract.StartRequest) *nodev1.StartRequest {
	out := &nodev1.StartRequest{Interface: in.Interface, PrivateKey: in.PrivateKey,
		ListenPort: uint32(in.ListenPort), Addresses: prefixes(in.Addresses), Mtu: uint32(in.MTU),
		KeepAliveSeconds: in.KeepAliveSeconds, Peers: make([]*nodev1.Peer, 0, len(in.Peers))}
	for _, p := range in.Peers {
		out.Peers = append(out.Peers, &nodev1.Peer{PublicKey: p.PublicKey, PresharedKey: p.PresharedKey, AllowedIps: prefixes(p.AllowedIPs)})
	}
	return out
}

func prefixes(in []netip.Prefix) []string {
	out := make([]string, len(in))
	for i, value := range in {
		out[i] = value.String()
	}
	return out
}

func result(in *nodev1.Status, err error) (contract.Status, error) {
	if err != nil {
		return contract.Status{}, wireError(err)
	}
	if in.GetListenPort() > math.MaxUint16 {
		return contract.Status{}, errors.New("invalid port from WireGuard Node")
	}
	return contract.Status{State: in.GetState(), NodeVersion: in.GetNodeVersion(), Interface: in.GetInterface(),
		Index: int(in.GetIndex()), ExecutionID: in.GetExecutionId(), ListenPort: uint16(in.GetListenPort())}, nil
}

func wireError(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.Canceled:
		return context.Canceled
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	}
	switch st.Message() {
	case "invalid_config", "interface_conflict", "stale_execution", "node_closed", "native_error", "rollback_failed":
		return &contract.Error{Code: st.Message()}
	default:
		return err
	}
}

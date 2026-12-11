// Package bridge provides a typed client for the independent WireGuard Node.
package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/httpapi"
	"google.golang.org/grpc"
)

type Config = contract.Config
type Peer = contract.Peer
type Routing = contract.Routing
type PolicyRoute = contract.PolicyRoute
type StartRequest = contract.StartRequest
type StartResult = contract.StartResult
type Info = contract.Info
type APIError = contract.Error

type operations interface {
	Start(context.Context, StartRequest) (StartResult, error)
	Info(context.Context) (Info, error)
	Stop(context.Context, string) error
	SyncPeers(context.Context, string, []Peer) (SyncResult, error)
	UpdatePeers(context.Context, string, []PeerChange) (SyncResult, error)
	UpdatePeersChunked(context.Context, string, [][]PeerChange) (SyncResult, error)
	InterfaceTraffic(context.Context, string, bool) (Traffic, error)
	PeerTraffic(context.Context, string, string, bool) ([]PeerUsage, error)
	DrainPeerTraffic(context.Context, string, uint32) (DrainResult, error)
	PeerActivity(context.Context, string, string) (PeerActivity, error)
	RuntimeStats(context.Context, string) (RuntimeStats, error)
	OpenLogs(context.Context, string) (LogStream, error)
	ProbeEgress(context.Context, string) (EgressResult, error)
	ValidateConfig(context.Context, StartRequest) (Validation, error)
	InspectInterface(context.Context, string) (InterfaceConfiguration, error)
	ListPeers(context.Context, string, PeerPageRequest) (PeerPage, error)
}

// Client can be reused by multiple goroutines.
type Client struct {
	api       operations
	closeIdle func()
}

// New creates a client for the daemon's private HTTP Unix socket.
func New(socket string) (*Client, error) {
	http, err := httpapi.New(socket)
	if err != nil {
		return nil, err
	}
	return &Client{api: http, closeIdle: http.CloseIdleConnections}, nil
}

// NewGRPC creates a client using a caller-owned connection.
func NewGRPC(conn *grpc.ClientConn) (*Client, error) {
	rpc, err := grpcapi.New(conn)
	if err != nil {
		return nil, err
	}
	return &Client{api: rpc}, nil
}

// CloseIdleConnections releases idle HTTP connections without stopping requests.
func (c *Client) CloseIdleConnections() {
	if c.closeIdle != nil {
		c.closeIdle()
	}
}

// Start starts a managed interface or attaches to a healthy equal config.
// Query Info after an interrupted request before choosing whether to retry.
func (c *Client) Start(ctx context.Context, req StartRequest) (StartResult, error) {
	return c.api.Start(ctx, req)
}

// Info returns the current interface and execution without applying a config.
func (c *Client) Info(ctx context.Context) (Info, error) {
	return c.api.Info(ctx)
}

// Stop removes the specified execution. A successful retry while stopped is
// harmless. A different active execution is never stopped by the request.
func (c *Client) Stop(ctx context.Context, executionID string) error {
	return c.api.Stop(ctx, executionID)
}

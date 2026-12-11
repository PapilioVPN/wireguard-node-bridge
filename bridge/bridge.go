// Package bridge provides a typed client for the independent WireGuard Node.
package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/httpapi"
	"google.golang.org/grpc"
)

type StartRequest = contract.StartRequest
type Peer = contract.Peer
type Status = contract.Status
type APIError = contract.Error

type api interface {
	Start(context.Context, StartRequest) (Status, error)
	Status(context.Context) (Status, error)
	Stop(context.Context, string) error
	ValidateConfig(context.Context, StartRequest) error
}

// Client can be reused by multiple goroutines.
type Client struct {
	api       api
	closeIdle func()
}

// New creates an HTTP client for the Node's absolute Unix socket path.
func New(socket string) (*Client, error) {
	http, err := httpapi.New(socket)
	if err != nil {
		return nil, err
	}
	return &Client{api: http, closeIdle: http.CloseIdleConnections}, nil
}

// NewGRPC uses a gRPC connection that the caller owns and closes.
func NewGRPC(conn *grpc.ClientConn) (*Client, error) {
	rpc, err := grpcapi.New(conn)
	if err != nil {
		return nil, err
	}
	return &Client{api: rpc}, nil
}

// CloseIdleConnections closes only the idle HTTP connections owned by Client.
func (c *Client) CloseIdleConnections() {
	if c.closeIdle != nil {
		c.closeIdle()
	}
}

// Start starts a managed interface or refreshes an equal-config execution.
func (c *Client) Start(ctx context.Context, req StartRequest) (Status, error) {
	return c.api.Start(ctx, req)
}

// Status reports the managed interface and its current execution identity.
func (c *Client) Status(ctx context.Context) (Status, error) {
	return c.api.Status(ctx)
}

// Stop stops the specified generation. It does not stop a different execution.
func (c *Client) Stop(ctx context.Context, executionID string) error {
	return c.api.Stop(ctx, executionID)
}

// ValidateConfig validates inputs without changing or reserving native state.
func (c *Client) ValidateConfig(ctx context.Context, req StartRequest) error {
	return c.api.ValidateConfig(ctx, req)
}

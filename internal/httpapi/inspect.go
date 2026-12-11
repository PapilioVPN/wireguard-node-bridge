package httpapi

import (
	"context"
	"net/http"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

func (c *Client) ValidateConfig(ctx context.Context, req contract.StartRequest) (contract.Validation, error) {
	var out contract.Validation
	err := c.request(ctx, http.MethodPost, "/v1/validate", req, &out)
	return out, err
}

func (c *Client) InspectInterface(ctx context.Context, id string) (contract.InterfaceConfiguration, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
	}{ExecutionID: id}
	var out contract.InterfaceConfiguration
	err := c.request(ctx, http.MethodPost, "/v1/interface/inspect", req, &out)
	return out, err
}

func (c *Client) ListPeers(ctx context.Context, id string, page contract.PeerPageRequest) (contract.PeerPage, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
		contract.PeerPageRequest
	}{ExecutionID: id, PeerPageRequest: page}
	var out contract.PeerPage
	err := c.request(ctx, http.MethodPost, "/v1/peers/list", req, &out)
	return out, err
}

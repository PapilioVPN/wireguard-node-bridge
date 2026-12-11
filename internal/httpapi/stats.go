package httpapi

import (
	"context"
	"net/http"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

func (c *Client) InterfaceTraffic(ctx context.Context, id string, reset bool) (contract.Traffic, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
		Reset       bool   `json:"reset"`
	}{ExecutionID: id, Reset: reset}
	var result contract.Traffic
	err := c.request(ctx, http.MethodPost, "/v1/stats/interface", req, &result)
	return result, err
}

func (c *Client) PeerTraffic(ctx context.Context, id, peerID string, reset bool) ([]contract.PeerUsage, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
		PeerID      string `json:"peer_id"`
		Reset       bool   `json:"reset"`
	}{ExecutionID: id, PeerID: peerID, Reset: reset}
	var result struct {
		Rows []contract.PeerUsage `json:"rows"`
	}
	err := c.request(ctx, http.MethodPost, "/v1/stats/peers", req, &result)
	return result.Rows, err
}

func (c *Client) PeerActivity(ctx context.Context, id, peerID string) (contract.PeerActivity, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
		PeerID      string `json:"peer_id"`
	}{ExecutionID: id, PeerID: peerID}
	var result contract.PeerActivity
	err := c.request(ctx, http.MethodPost, "/v1/stats/peers/activity", req, &result)
	return result, err
}

func (c *Client) RuntimeStats(ctx context.Context, id string) (contract.RuntimeStats, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
	}{ExecutionID: id}
	var result contract.RuntimeStats
	err := c.request(ctx, http.MethodPost, "/v1/stats/runtime", req, &result)
	return result, err
}

func (c *Client) DrainPeerTraffic(ctx context.Context, id string, limit uint32) (contract.DrainResult, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
		Limit       uint32 `json:"limit"`
	}{ExecutionID: id, Limit: limit}
	var out contract.DrainResult
	err := c.request(ctx, http.MethodPost, "/v1/stats/peers/drain", req, &out)
	return out, err
}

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

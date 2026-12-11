package httpapi

import (
	"context"
	"net/http"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

func (c *Client) ProbeEgress(ctx context.Context, id string) (contract.EgressResult, error) {
	req := struct {
		ExecutionID string `json:"execution_id"`
	}{ExecutionID: id}
	var out contract.EgressResult
	err := c.request(ctx, http.MethodPost, "/v1/egress/probe", req, &out)
	return out, err
}

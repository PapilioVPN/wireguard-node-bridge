package httpapi

import (
	"context"
	"net/http"
)

func (c *Client) Stop(ctx context.Context, id string) error {
	return c.request(ctx, http.MethodPost, "/v1/stop", struct {
		ExecutionID string `json:"execution_id"`
	}{ExecutionID: id}, nil)
}

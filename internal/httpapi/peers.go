package httpapi

import (
	"context"
	"net/http"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

func (c *Client) SyncPeers(ctx context.Context, id string, input []contract.Peer) (contract.SyncResult, error) {
	type roster struct {
		Peers []contract.Peer `json:"peers"`
	}
	req := struct {
		ExecutionID string `json:"execution_id"`
		Roster      roster `json:"roster"`
	}{ExecutionID: id, Roster: roster{Peers: input}}
	var out contract.SyncResult
	err := c.request(ctx, http.MethodPost, "/v1/peers/sync", req, &out)
	return out, err
}

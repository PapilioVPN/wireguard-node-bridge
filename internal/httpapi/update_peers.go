package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

func (c *Client) UpdatePeers(ctx context.Context, id string, changes []contract.PeerChange) (contract.SyncResult, error) {
	req := struct {
		ExecutionID string                `json:"execution_id"`
		Changes     []contract.PeerChange `json:"changes"`
	}{ExecutionID: id, Changes: changes}
	var result contract.SyncResult
	err := c.request(ctx, http.MethodPost, "/v1/peers/update", req, &result)
	return result, err
}

func (c *Client) UpdatePeersChunked(ctx context.Context, id string, chunks [][]contract.PeerChange) (contract.SyncResult, error) {
	reader, writer := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		encoder := json.NewEncoder(writer)
		for i, changes := range chunks {
			frame := struct {
				ExecutionID string                `json:"execution_id"`
				Index       uint32                `json:"index"`
				Last        bool                  `json:"last"`
				Changes     []contract.PeerChange `json:"changes"`
			}{ExecutionID: id, Index: uint32(i), Last: i == len(chunks)-1, Changes: changes}
			if err := encoder.Encode(frame); err != nil {
				_ = writer.CloseWithError(err)
				return
			}
		}
		_ = writer.Close()
	}()
	defer func() {
		_ = reader.Close()
		<-done
	}()
	var result contract.SyncResult
	err := c.send(ctx, http.MethodPost, "/v1/peers/update/chunks", "application/x-ndjson", reader, &result)
	return result, err
}

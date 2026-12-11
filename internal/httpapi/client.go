package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

type Client struct {
	http *http.Client
}

func New(socket string) (*Client, error) {
	if !filepath.IsAbs(socket) || filepath.Clean(socket) != socket {
		return nil, errors.New("socket path must be absolute and clean")
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
		MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second,
	}
	return &Client{http: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}}, nil
}

func (c *Client) CloseIdleConnections() { c.http.CloseIdleConnections() }

func (c *Client) Start(ctx context.Context, req contract.StartRequest) (contract.Status, error) {
	var out contract.Status
	err := c.request(ctx, http.MethodPost, "/v1/start", req, &out)
	return out, err
}

func (c *Client) Status(ctx context.Context) (contract.Status, error) {
	var out contract.Status
	err := c.request(ctx, http.MethodGet, "/v1/status", nil, &out)
	return out, err
}

func (c *Client) Stop(ctx context.Context, id string) error {
	return c.request(ctx, http.MethodPost, "/v1/stop", struct {
		ExecutionID string `json:"execution_id"`
	}{ExecutionID: id}, nil)
}

func (c *Client) ValidateConfig(ctx context.Context, req contract.StartRequest) error {
	return c.request(ctx, http.MethodPost, "/v1/config/validate", req, nil)
}

func (c *Client) request(ctx context.Context, method, path string, input, out any) error {
	var body io.Reader
	if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path, body)
	if err != nil {
		return err
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, 16<<10))
	if res.StatusCode >= 400 {
		var failure struct {
			Code string `json:"code"`
		}
		if err := decoder.Decode(&failure); err != nil || failure.Code == "" {
			return errors.New("invalid error from WireGuard Node")
		}
		return &contract.Error{Code: failure.Code}
	}
	if out != nil && res.StatusCode == http.StatusOK {
		return decoder.Decode(out)
	}
	if out == nil && res.StatusCode == http.StatusNoContent {
		return nil
	}
	return errors.New("unexpected HTTP response from WireGuard Node")
}

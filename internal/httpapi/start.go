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

func (c *Client) Start(ctx context.Context, req contract.StartRequest) (contract.StartResult, error) {
	var result contract.StartResult
	err := c.request(ctx, http.MethodPost, "/v1/start", req, &result)
	return result, err
}

func (c *Client) Info(ctx context.Context) (contract.Info, error) {
	var result contract.Info
	err := c.request(ctx, http.MethodGet, "/v1/info", nil, &result)
	return result, err
}

func (c *Client) request(ctx context.Context, method, route string, input, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	return c.send(ctx, method, route, "application/json", body, output)
}

func (c *Client) send(ctx context.Context, method, route, contentType string, body io.Reader, output any) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost"+route, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if output == nil && response.StatusCode == http.StatusNoContent {
		return nil
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 4<<20))
	if output != nil && response.StatusCode == http.StatusOK {
		return decoder.Decode(output)
	}
	return decodeFailure(decoder)
}

func decodeFailure(decoder *json.Decoder) error {
	var out struct {
		Code string `json:"code"`
	}
	if err := decoder.Decode(&out); err != nil || out.Code == "" {
		return errors.New("unexpected WireGuard Node response")
	}
	switch out.Code {
	case "canceled":
		return context.Canceled
	case "deadline_exceeded":
		return context.DeadlineExceeded
	default:
		return &contract.Error{Code: out.Code}
	}
}

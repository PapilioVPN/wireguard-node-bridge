package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

type logStream struct {
	body    io.ReadCloser
	scanner *bufio.Scanner
	end     error
}

func (c *Client) OpenLogs(ctx context.Context, id string) (contract.LogStream, error) {
	query := url.Values{"execution_id": {id}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/v1/logs?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	out, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if out.StatusCode != http.StatusOK {
		defer out.Body.Close()
		return nil, decodeFailure(json.NewDecoder(io.LimitReader(out.Body, 4<<20)))
	}
	if out.Header.Get("Content-Type") != "application/x-ndjson" {
		out.Body.Close()
		return nil, errors.New("unexpected WireGuard Node log format")
	}
	return &logStream{body: out.Body, scanner: bufio.NewScanner(out.Body)}, nil
}

func (s *logStream) Next() (contract.LogRecord, error) {
	if s.end != nil {
		return contract.LogRecord{}, s.end
	}
	out, err := s.read()
	s.end = err
	return out, err
}

func (s *logStream) read() (contract.LogRecord, error) {
	if !s.scanner.Scan() {
		if err := s.scanner.Err(); err != nil {
			return contract.LogRecord{}, err
		}
		return contract.LogRecord{}, io.ErrUnexpectedEOF
	}
	var frame struct {
		contract.LogRecord
		End  bool   `json:"end"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(s.scanner.Bytes(), &frame); err != nil {
		return contract.LogRecord{}, err
	}
	switch {
	case frame.End:
		return contract.LogRecord{}, io.EOF
	case frame.Code != "":
		return contract.LogRecord{}, &contract.Error{Code: frame.Code}
	case frame.Sequence == 0:
		return contract.LogRecord{}, errors.New("invalid WireGuard Node log record")
	default:
		return frame.LogRecord, nil
	}
}

func (s *logStream) Close() error { return s.body.Close() }

package grpcapi

import (
	"context"
	"errors"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
	"github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1"
	"google.golang.org/grpc"
)

type logStream struct {
	cancel context.CancelFunc
	reader grpc.ServerStreamingClient[nodev1.LogRecord]
}

func (c *Client) OpenLogs(ctx context.Context, id string) (contract.LogStream, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	reader, err := c.rpc.OpenLogs(streamCtx, &nodev1.LogRequest{ExecutionId: id})
	if err != nil {
		cancel()
		return nil, wireError(err)
	}
	header, err := reader.Header()
	if err == nil && len(header.Get("wireguard-node-logs")) == 0 {
		// The status of a trailers-only rejection is read via Recv.
		_, err = reader.Recv()
		if err == nil {
			err = errors.New("missing WireGuard Node log acknowledgement")
		}
	}
	if err != nil {
		cancel()
		return nil, wireError(err)
	}
	return &logStream{cancel: cancel, reader: reader}, nil
}

func (s *logStream) Next() (contract.LogRecord, error) {
	out, err := s.reader.Recv()
	if err != nil {
		return contract.LogRecord{}, wireError(err)
	}
	if out.GetSequence() == 0 {
		return contract.LogRecord{}, errors.New("invalid WireGuard Node log record")
	}
	return contract.LogRecord{Sequence: out.GetSequence(), Detail: out.GetDetail()}, nil
}

func (s *logStream) Close() error {
	s.cancel()
	return nil
}

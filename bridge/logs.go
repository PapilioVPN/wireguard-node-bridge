package bridge

import (
	"context"

	"github.com/PapilioVPN/wireguard-node-bridge/internal/contract"
)

// LogRecord is a sequenced WireGuard Node diagnostic line.
type LogRecord = contract.LogRecord

// LogStream replays recent records and follows live events until the
// execution ends. A reading error other than io.EOF means it did not end
// cleanly. The caller owns the stream and must close it.
type LogStream = contract.LogStream

// OpenLogs follows the requested execution over the client's transport.
func (c *Client) OpenLogs(ctx context.Context, executionID string) (LogStream, error) {
	return c.api.OpenLogs(ctx, executionID)
}

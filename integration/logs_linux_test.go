package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestNativeLogs(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			client, _, stop := launchNode(t, binary, transport, false)
			_, err := client.OpenLogs(ctx, "")
			expectError(t, err, "invalid_config")
			_, err = client.OpenLogs(ctx, strings.Repeat("0", 32))
			expectError(t, err, "interface_not_started")
			i += 60
			subnet := fmt.Sprintf("10.77.%d", i)
			server, peer := run(t, "", "wg", "genkey"), run(t, "", "wg", "genkey")
			req := bridge.StartRequest{Config: bridge.Config{Name: fmt.Sprintf("wglogs%d", i), PrivateKey: server, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}},
				Peers: []bridge.Peer{{ID: "test-peer", PublicKey: run(t, peer, "wg", "pubkey"),
					AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}}}}
			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			a, b := openLogs(t, ctx, client, started.ExecutionID), openLogs(t, ctx, client, started.ExecutionID)
			first := expectLine(t, a, 1, "initialized successfully")
			if other := expectLine(t, b, 1, "initialized successfully"); first != other || strings.Contains(first.Detail, server) {
				t.Fatal("replay differed between readers or exposed private configuration")
			}
			ping, _ := tunnel(t, i, run(t, server, "wg", "pubkey"), peer, req.Config.ListenPort)
			ping()
			cancelCtx, closeRead := context.WithCancel(ctx)
			c := openLogs(t, cancelCtx, client, started.ExecutionID)
			expectLine(t, c, 1, "initialized successfully")
			closeRead()
			if _, err := c.Next(); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled log reader: %v", err)
			}
			if _, err := client.SyncPeers(ctx, started.ExecutionID, nil); err != nil {
				t.Fatal(err)
			}
			for _, s := range []bridge.LogStream{a, b} {
				expectLine(t, s, 2, "removed=1")
			}
			req.Config.Name += "r"
			req.Peers = nil
			replacement, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []bridge.LogStream{a, b} {
				expectLine(t, s, 3, "shutdown complete for replacement")
				expectEnd(t, s)
			}
			_, err = client.OpenLogs(ctx, started.ExecutionID)
			expectError(t, err, "stale_execution")
			s := openLogs(t, ctx, client, replacement.ExecutionID)
			expectLine(t, s, 1, req.Config.Name+" initialized")
			if err := client.Stop(ctx, replacement.ExecutionID); err != nil {
				t.Fatal(err)
			}
			expectLine(t, s, 2, "shutdown complete")
			expectEnd(t, s)
			_, err = client.OpenLogs(ctx, replacement.ExecutionID)
			expectError(t, err, "interface_not_started")

			// With a stream still attached, SIGTERM must drain rather than
			// relying on the transport shutdown deadline to break the read.
			final, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			ending := openLogs(t, ctx, client, final.ExecutionID)
			expectLine(t, ending, 1, "initialized successfully")
			start := time.Now()
			stop()
			if time.Since(start) >= 4*time.Second {
				t.Fatal("daemon waited for the transport shutdown deadline")
			}
			expectLine(t, ending, 2, "shutdown complete")
			expectEnd(t, ending)
		})
	}
}

func openLogs(t *testing.T, ctx context.Context, client *bridge.Client, id string) bridge.LogStream {
	t.Helper()
	s, err := client.OpenLogs(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func expectLine(t *testing.T, s bridge.LogStream, seq uint64, text string) bridge.LogRecord {
	t.Helper()
	r, err := s.Next()
	if err != nil || r.Sequence != seq || !strings.Contains(r.Detail, text) {
		t.Fatalf("want log %d containing %q, got %+v: %v", seq, text, r, err)
	}
	return r
}

func expectEnd(t *testing.T, s bridge.LogStream) {
	t.Helper()
	for range 2 {
		if _, err := s.Next(); !errors.Is(err, io.EOF) {
			t.Fatalf("expected clean EOF, got %v", err)
		}
	}
}

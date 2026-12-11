package integration_test

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestRuntimeStatsNative(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			client, _ := startNode(t, binary, transport, false)
			name := fmt.Sprintf("wgruntime%d", i)
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: run(t, "", "wg", "genkey"), ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(fmt.Sprintf("10.77.%d.1/24", 45+i))}}}
			_, err := client.RuntimeStats(ctx, "")
			expectError(t, err, "invalid_config")
			_, err = client.RuntimeStats(ctx, "00000000000000000000000000000000")
			expectError(t, err, "interface_not_started")
			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			read := func(id string) bridge.RuntimeStats {
				t.Helper()
				got, err := client.RuntimeStats(ctx, id)
				if err != nil || got.Goroutines == 0 || got.AllocBytes == 0 || got.SysBytes < got.AllocBytes ||
					got.TotalAllocBytes < got.AllocBytes || got.Mallocs < got.Frees || got.Mallocs-got.Frees != got.LiveObjects {
					t.Fatalf("runtime stats = %+v, %v", got, err)
				}
				return got
			}
			first := read(started.ExecutionID)
			if first.UptimeSeconds != 0 {
				t.Fatalf("initial uptime = %d", first.UptimeSeconds)
			}
			wait(t, 3*time.Second, func() bool { return read(started.ExecutionID).UptimeSeconds >= 1 })
			attached, err := client.Start(ctx, req)
			if err != nil || !attached.Attached || attached.ExecutionID != started.ExecutionID || read(attached.ExecutionID).UptimeSeconds < 1 {
				t.Fatalf("attach restarted the interface clock: %+v, %v", attached, err)
			}
			run(t, "", "ip", "link", "set", name, "down")
			down := read(started.ExecutionID)
			run(t, "", "ip", "link", "del", name)
			run(t, "", "ip", "link", "add", name, "type", "wireguard")
			_, err = client.RuntimeStats(ctx, started.ExecutionID)
			expectError(t, err, "interface_not_started")
			if err := client.Stop(ctx, started.ExecutionID); err != nil {
				t.Fatal(err)
			}
			run(t, "", "ip", "link", "show", "dev", name) // Stop must not delete the foreign link.
			run(t, "", "ip", "link", "del", name)
			_, err = client.RuntimeStats(ctx, started.ExecutionID)
			expectError(t, err, "interface_not_started")
			replacement, err := client.Start(ctx, req)
			if err != nil || replacement.ExecutionID == started.ExecutionID {
				t.Fatalf("replacement = %+v, %v", replacement, err)
			}
			_, err = client.RuntimeStats(ctx, started.ExecutionID)
			expectError(t, err, "stale_execution")
			next := read(replacement.ExecutionID)
			if next.UptimeSeconds != 0 || next.TotalAllocBytes < down.TotalAllocBytes || next.GCCycles < down.GCCycles || next.PauseTotalNS < down.PauseTotalNS {
				t.Fatalf("replacement reset more than the execution clock: old=%+v new=%+v", down, next)
			}
		})
	}
}

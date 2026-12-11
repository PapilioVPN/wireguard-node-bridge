package integration_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestAuthoritativePeersNative(t *testing.T) {
	binary := nativeBinary(t)
	for index, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			i := index + 10
			name, subnet := fmt.Sprintf("wgpeers%d", i), fmt.Sprintf("10.77.%d", i)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			client, _ := startNode(t, binary, transport, false)
			server := run(t, "", "wg", "genkey")
			firstPrivate := run(t, "", "wg", "genkey")
			first := bridge.Peer{ID: "one", PublicKey: run(t, firstPrivate, "wg", "pubkey"),
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}}
			second := bridge.Peer{ID: "two", PublicKey: run(t, run(t, "", "wg", "genkey"), "wg", "pubkey"),
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".3/32")}}
			third := second
			third.PublicKey = run(t, run(t, "", "wg", "genkey"), "wg", "pubkey")
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: server, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}}, Peers: []bridge.Peer{first}}
			execution, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			ping, _ := tunnel(t, i, run(t, server, "wg", "pubkey"), firstPrivate, req.Config.ListenPort)
			ping()
			rxTx := peerValues(t, name, first.PublicKey, "transfer")
			handshake := peerValues(t, name, first.PublicKey, "latest-handshakes")
			if rxTx == "0 0" || handshake == "0" {
				t.Fatal("fixture did not establish traffic and a handshake")
			}
			checkUntouched := func() {
				t.Helper()
				if peerValues(t, name, first.PublicKey, "transfer") != rxTx ||
					peerValues(t, name, first.PublicKey, "latest-handshakes") != handshake {
					t.Fatal("untouched peer counters or handshake were reset")
				}
			}

			got, err := client.SyncPeers(ctx, execution.ExecutionID, []bridge.Peer{first, second})
			expectSync(t, got, err, 1, 0, 0)
			checkRoster(t, name, first.PublicKey, second.PublicKey)
			checkUntouched()
			got, err = client.SyncPeers(ctx, execution.ExecutionID, []bridge.Peer{second, first})
			expectSync(t, got, err, 0, 0, 0)
			checkUntouched()
			got, err = client.SyncPeers(ctx, execution.ExecutionID, []bridge.Peer{first, third})
			expectSync(t, got, err, 1, 0, 1)
			checkRoster(t, name, first.PublicKey, third.PublicKey)
			checkUntouched()

			conflict := third
			conflict.AllowedIPs = first.AllowedIPs
			_, err = client.SyncPeers(ctx, execution.ExecutionID, []bridge.Peer{first, conflict})
			expectError(t, err, "invalid_config")
			checkRoster(t, name, first.PublicKey, third.PublicKey)

			occupied, err := net.ListenPacket("udp4", "0.0.0.0:0")
			if err != nil {
				t.Fatal(err)
			}
			defer occupied.Close()
			blocked := req
			blocked.Config.ListenPort = uint16(occupied.LocalAddr().(*net.UDPAddr).Port)
			_, err = client.Start(ctx, blocked)
			expectError(t, err, "start_failed")
			latest, err := client.Info(ctx)
			if err != nil || !latest.Started || latest.ExecutionID == execution.ExecutionID {
				t.Fatalf("Start recovery did not restore execution: %+v, %v", latest, err)
			}
			checkRoster(t, name, first.PublicKey, third.PublicKey)

			_, err = client.SyncPeers(ctx, execution.ExecutionID, nil)
			expectError(t, err, "stale_execution")
			checkRoster(t, name, first.PublicKey, third.PublicKey)
			got, err = client.SyncPeers(ctx, latest.ExecutionID, nil)
			expectSync(t, got, err, 0, 0, 2)
			checkRoster(t, name)
			info, err := client.Info(ctx)
			if err != nil || info.ExecutionID != latest.ExecutionID || info.Index != latest.Index {
				t.Fatalf("full clear replaced the interface: %+v, %v", info, err)
			}
		})
	}
}

func expectSync(t *testing.T, got bridge.SyncResult, err error, added, updated, removed uint32) {
	t.Helper()
	if err != nil || got.Added != added || got.Updated != updated || got.Removed != removed {
		t.Fatalf("sync returned %+v, %v; want %d added, %d updated, %d removed", got, err, added, updated, removed)
	}
}

func checkRoster(t *testing.T, name string, keys ...string) {
	t.Helper()
	got := strings.Fields(run(t, "", "wg", "show", name, "peers"))
	if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(keys))) {
		t.Fatalf("native roster: got %d keys, expected %d", len(got), len(keys))
	}
}

func peerValues(t *testing.T, name, key, field string) string {
	t.Helper()
	for _, line := range strings.Split(run(t, "", "wg", "show", name, field), "\n") {
		columns := strings.Fields(line)
		if len(columns) > 1 && columns[0] == key {
			return strings.Join(columns[1:], " ")
		}
	}
	t.Fatalf("missing native peer field %s", field)
	return ""
}

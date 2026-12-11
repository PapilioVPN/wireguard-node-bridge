package integration_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestPeerTrafficNative(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			i += 40
			name, subnet := fmt.Sprintf("wgpeercount%d", i), fmt.Sprintf("10.77.%d", i)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			client, _ := startNode(t, binary, transport, false, "-peer-sample-interval", "150ms")
			server, remote := run(t, "", "wg", "genkey"), run(t, "", "wg", "genkey")
			a := bridge.Peer{ID: "a", PublicKey: run(t, remote, "wg", "pubkey"),
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}}
			b := bridge.Peer{ID: "b", PublicKey: run(t, run(t, "", "wg", "genkey"), "wg", "pubkey"),
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".3/32")}}
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: server, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}}, Peers: []bridge.Peer{a, b}}
			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			read := func(who string, reset bool) []bridge.PeerUsage {
				t.Helper()
				rows, err := client.PeerTraffic(ctx, started.ExecutionID, who, reset)
				if err != nil || rows == nil {
					t.Fatalf("peer traffic %q reset=%t: %+v, %v", who, reset, rows, err)
				}
				return rows
			}
			check := func(who string, reset bool, want ...bridge.PeerUsage) {
				t.Helper()
				if got := read(who, reset); !slices.Equal(got, want) {
					t.Fatalf("traffic %q reset=%t = %+v, want %+v", who, reset, got, want)
				}
			}
			check("", false)
			ping, sendUDP := tunnel(t, i, run(t, server, "wg", "pubkey"), remote, req.Config.ListenPort)
			ping()
			listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(subnet + ".1")})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			oneWay := func() {
				t.Helper()
				if err := listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
					t.Fatal(err)
				}
				sendUDP(listener.LocalAddr().(*net.UDPAddr).Port)
				var payload [32]byte
				n, _, err := listener.ReadFromUDP(payload[:])
				if err != nil || string(payload[:n]) != "asymmetric" {
					t.Fatalf("asymmetric tunnel traffic = %q, %v", payload[:n], err)
				}
			}
			oneWay()
			native := readPeerCounters(t, name, a.PublicKey)
			if native.DownlinkBytes == 0 || native.UplinkBytes == 0 || native.DownlinkBytes == native.UplinkBytes {
				t.Fatalf("fixture did not generate asymmetric traffic: %+v", native)
			}
			row := bridge.PeerUsage{ID: a.ID, PublicKey: a.PublicKey, Traffic: native}
			wait(t, 3*time.Second, func() bool { return slices.Equal(read(a.ID, false), []bridge.PeerUsage{row}) })
			check(b.ID, false)
			activity, err := client.PeerActivity(ctx, started.ExecutionID, a.ID)
			if err != nil || !activity.Online || activity.LastHandshakeUnix == 0 || activity.LastActiveUnix == 0 || activity.EndpointIP != fmt.Sprintf("198.18.%d.2", i) {
				t.Fatalf("activity = %+v, %v", activity, err)
			}
			check(a.ID, true, row)
			check("", false)
			if readPeerCounters(t, name, a.PublicKey) != native {
				t.Fatal("reset changed native counters")
			}

			oneWay()
			row.Traffic = subtractTraffic(readPeerCounters(t, name, a.PublicKey), native)
			if row.Traffic.DownlinkBytes == 0 || row.Traffic.UplinkBytes != 0 {
				t.Fatalf("one-way traffic = %+v", row.Traffic)
			}
			wait(t, 3*time.Second, func() bool { return slices.Equal(read(a.ID, false), []bridge.PeerUsage{row}) })
			_, err = client.DrainPeerTraffic(ctx, started.ExecutionID, 257)
			expectError(t, err, "invalid_config")
			drained, err := client.DrainPeerTraffic(ctx, started.ExecutionID, 1)
			if err != nil || drained.More || !slices.Equal(drained.Rows, []bridge.PeerUsage{row}) ||
				readPeerCounters(t, name, a.PublicKey) != (bridge.Traffic{UplinkBytes: native.UplinkBytes + row.Traffic.UplinkBytes,
					DownlinkBytes: native.DownlinkBytes + row.Traffic.DownlinkBytes}) {
				t.Fatalf("live drain changed native counters or returned the wrong pending usage: %+v %v", drained, err)
			}
			check(a.ID, false)
			native = readPeerCounters(t, name, a.PublicKey)
			oneWay()
			row.Traffic = subtractTraffic(readPeerCounters(t, name, a.PublicKey), native)
			got, err := client.UpdatePeer(ctx, started.ExecutionID, bridge.PeerChange{Remove: true, Peer: bridge.Peer{ID: a.ID}})
			expectSync(t, got, err, 0, 0, 1)
			check(a.ID, true)
			activity, err = client.PeerActivity(ctx, started.ExecutionID, a.ID)
			if want := (bridge.PeerActivity{ID: a.ID}); err != nil || activity != want {
				t.Fatalf("removed peer activity = %+v, %v; want %+v", activity, err, want)
			}
			row.Retired = true
			check("", false, row)
			drained, err = client.DrainPeerTraffic(ctx, started.ExecutionID, 1)
			if err != nil || drained.More || !slices.Equal(drained.Rows, []bridge.PeerUsage{row}) {
				t.Fatalf("retired peer drain: %+v %v", drained, err)
			}
			check("", false)
			_, err = client.PeerActivity(ctx, started.ExecutionID, "")
			expectError(t, err, "invalid_config")

			prev := started.ExecutionID
			if err := client.Stop(ctx, prev); err != nil {
				t.Fatal(err)
			}
			started, err = client.Start(ctx, req)
			if err != nil || started.ExecutionID == prev {
				t.Fatalf("replacement execution = %+v, %v", started, err)
			}
			_, err = client.PeerTraffic(ctx, prev, "", true)
			expectError(t, err, "stale_execution")
			_, err = client.DrainPeerTraffic(ctx, prev, 1)
			expectError(t, err, "stale_execution")
			check("", false)
		})
	}
}

func readPeerCounters(t *testing.T, name, key string) bridge.Traffic {
	t.Helper()
	var counter bridge.Traffic
	n, err := fmt.Sscan(peerValues(t, name, key, "transfer"), &counter.DownlinkBytes, &counter.UplinkBytes)
	if n != 2 || err != nil {
		t.Fatalf("read native peer counters: %v", err)
	}
	return counter
}

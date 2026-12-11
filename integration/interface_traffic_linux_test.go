package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestInterfaceTrafficNative(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			i += 30
			name, subnet := fmt.Sprintf("wgtraffic%d", i), fmt.Sprintf("10.77.%d", i)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			client, _ := startNode(t, binary, transport, false)
			server := run(t, "", "wg", "genkey")
			remotePrivate := run(t, "", "wg", "genkey")
			req := bridge.StartRequest{
				Config: bridge.Config{Name: name, PrivateKey: server, ListenPort: udpPort(t),
					Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}},
				Peers: []bridge.Peer{{ID: "one", PublicKey: run(t, remotePrivate, "wg", "pubkey"),
					AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}}},
			}
			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			ping, sendUDP := tunnel(t, i, run(t, server, "wg", "pubkey"), remotePrivate, req.Config.ListenPort)
			ping()
			baseline := readNativeTraffic(t, name)
			if baseline.UplinkBytes == 0 || baseline.DownlinkBytes == 0 {
				t.Fatal("kernel counters did not record fixture traffic")
			}
			expect := func(reset bool, want bridge.Traffic) {
				t.Helper()
				got, err := client.InterfaceTraffic(ctx, started.ExecutionID, reset)
				if err != nil || got != want {
					t.Fatalf("traffic reset=%v got %+v, %v; want %+v", reset, got, err, want)
				}
			}
			expect(false, bridge.Traffic{})
			listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(subnet + ".1")})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			if err := listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			sendUDP(listener.LocalAddr().(*net.UDPAddr).Port)
			var packet [32]byte
			n, _, err := listener.ReadFromUDP(packet[:])
			if err != nil || string(packet[:n]) != "asymmetric" {
				t.Fatalf("asymmetric tunnel traffic = %q, %v", packet[:n], err)
			}
			latest := readNativeTraffic(t, name)
			delta := subtractTraffic(latest, baseline)
			if delta.UplinkBytes != 0 || delta.DownlinkBytes == 0 {
				t.Fatalf("one-way RX must be downlink in the reference contract: %+v", delta)
			}
			expect(false, delta)
			expect(false, delta)
			expect(true, delta)
			expect(false, bridge.Traffic{})
			if readNativeTraffic(t, name) != latest {
				t.Fatal("reset changed the kernel's native counters")
			}
			ping()
			expect(false, subtractTraffic(readNativeTraffic(t, name), latest))

			previous := started.ExecutionID
			if err := client.Stop(ctx, previous); err != nil {
				t.Fatal(err)
			}
			started, err = client.Start(ctx, req)
			if err != nil || started.ExecutionID == previous {
				t.Fatalf("replacement generation = %+v, %v", started, err)
			}
			_, err = client.InterfaceTraffic(ctx, previous, true)
			expectError(t, err, "stale_execution")
			expect(false, bridge.Traffic{})
		})
	}
}

func readNativeTraffic(t *testing.T, name string) bridge.Traffic {
	t.Helper()
	var rows []struct {
		Stats struct {
			Rx struct{ Bytes uint64 }
			Tx struct{ Bytes uint64 }
		} `json:"stats64"`
	}
	if err := json.Unmarshal([]byte(run(t, "", "ip", "-s", "-j", "link", "show", "dev", name)), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("read native link counters: %v", err)
	}
	return bridge.Traffic{UplinkBytes: rows[0].Stats.Tx.Bytes, DownlinkBytes: rows[0].Stats.Rx.Bytes}
}

func subtractTraffic(a, b bridge.Traffic) bridge.Traffic {
	return bridge.Traffic{UplinkBytes: a.UplinkBytes - b.UplinkBytes, DownlinkBytes: a.DownlinkBytes - b.DownlinkBytes}
}

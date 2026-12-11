package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestStartNative(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 26*time.Second)
			defer cancel()
			name, subnet := fmt.Sprintf("wglive%d", i), fmt.Sprintf("10.77.%d", i)
			client, httpSocket := startNode(t, binary, transport, false)
			server := run(t, "", "wg", "genkey")
			peerPrivate := run(t, "", "wg", "genkey")
			peer := run(t, peerPrivate, "wg", "pubkey")
			newPeer := run(t, run(t, "", "wg", "genkey"), "wg", "pubkey")
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: server, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24"), netip.MustParsePrefix("2001:db8:14::1/64")}},
				Peers: []bridge.Peer{{ID: "original", PublicKey: peer, AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}},
					{ID: "excluded", PublicKey: "bad", AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".3/32")}}}}
			premature, stop := context.WithCancel(ctx)
			stop()
			if _, err := client.Start(premature, req); !errors.Is(err, context.Canceled) {
				t.Fatalf("pre-admission cancel returned %v", err)
			}
			ifaceMissing(t, name)
			if transport == "http" {
				incomplete, err := net.Dial("unix", httpSocket)
				if err != nil {
					t.Fatal(err)
				}
				_, err = io.WriteString(incomplete, "POST /v1/start HTTP/1.1\r\nHost: localhost\r\nContent-Length: 4096\r\n\r\n{")
				if err != nil {
					_ = incomplete.Close()
					t.Fatal(err)
				}
				_ = incomplete.Close()
				info, err := client.Info(ctx)
				if err != nil || info.ExecutionID != "" {
					t.Fatalf("partial request body admitted a Start: %+v, %v", info, err)
				}
				ifaceMissing(t, name)
			}
			run(t, "", "ip", "link", "add", name, "type", "dummy")
			t.Cleanup(func() { _ = exec.Command("ip", "link", "del", name).Run() })
			_, err := client.Start(ctx, req)
			expectError(t, err, "interface_occupied")
			if links := run(t, "", "ip", "-d", "link", "show", "dev", name); !strings.Contains(links, "dummy") {
				t.Fatal("foreign interface was changed")
			}
			run(t, "", "ip", "link", "del", name)

			first, err := client.Start(ctx, req)
			if err != nil || !first.Started || first.Attached || first.Index == 0 || !slices.Equal(first.ExcludedPeers, []string{"excluded"}) {
				t.Fatalf("cold Start got %+v, %v", first, err)
			}
			ping, _ := tunnel(t, i, run(t, server, "wg", "pubkey"), peerPrivate, req.Config.ListenPort)
			ping()
			if handshakes := strings.Fields(run(t, "", "wg", "show", name, "latest-handshakes")); len(handshakes) != 2 || handshakes[1] == "0" {
				t.Fatal("no real WireGuard handshake")
			}

			other := req
			other.Peers = []bridge.Peer{{ID: "new", PublicKey: newPeer, AllowedIPs: req.Peers[0].AllowedIPs}}
			attached, err := client.Start(ctx, other)
			if err != nil || !attached.Attached || attached.ExecutionID != first.ExecutionID || attached.Index != first.Index ||
				run(t, "", "wg", "show", name, "peers") != peer {
				t.Fatalf("equal Start failed to preserve execution and peers: %+v, %v", attached, err)
			}
			invalid := req
			invalid.Config.PrivateKey = "invalid"
			_, err = client.Start(ctx, invalid)
			expectError(t, err, "invalid_config")
			still, err := client.Info(ctx)
			if err != nil || still.ExecutionID != first.ExecutionID {
				t.Fatalf("invalid replacement changed execution: %+v, %v", still, err)
			}
			ping()

			occupied, err := net.ListenPacket("udp4", "0.0.0.0:0")
			if err != nil {
				t.Fatal(err)
			}
			defer occupied.Close()
			blocked := req
			blocked.Config.ListenPort = uint16(occupied.LocalAddr().(*net.UDPAddr).Port)
			_, err = client.Start(ctx, blocked)
			expectError(t, err, "start_failed")
			restored, err := client.Info(ctx)
			if err != nil || !restored.Started || restored.ExecutionID == first.ExecutionID ||
				run(t, "", "wg", "show", name, "peers") != peer ||
				run(t, "", "wg", "show", name, "listen-port") != fmt.Sprint(req.Config.ListenPort) {
				t.Fatalf("runtime failure did not restore old interface settings and peers: %+v, %v", restored, err)
			}

			run(t, "", "ip", "link", "del", name)
			other.KeepAliveSeconds = 1
			repaired, err := client.Start(ctx, other)
			if err != nil || !repaired.Started || repaired.Attached || repaired.ExecutionID == restored.ExecutionID ||
				run(t, "", "wg", "show", name, "peers") != newPeer {
				t.Fatalf("lost link did not repair using incoming peers: %+v, %v", repaired, err)
			}
			time.Sleep(6 * time.Second)
			if !linkExists(name) {
				t.Fatal("interface expired before the reference watchdog interval")
			}
			wait(t, 7*time.Second, func() bool { return !linkExists(name) })
		})
	}
}

func TestStartAfterCallerLeaves(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			client, _ := startNode(t, binary, transport, true)
			name := fmt.Sprintf("wgdetach%d", i)
			req := bridge.StartRequest{Config: bridge.Config{Name: name,
				PrivateKey: run(t, "", "wg", "genkey"), ListenPort: udpPort(t)}}
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			caller, disconnect := context.WithCancel(ctx)
			defer disconnect()
			done := make(chan error, 1)
			go func() {
				_, err := client.Start(caller, req)
				done <- err
			}()
			wait(t, 5*time.Second, func() bool { return linkExists(name) })
			if strings.Contains(run(t, "", "ip", "-o", "link", "show", "dev", name), "UP") {
				t.Fatal("fixture did not observe the admitted Start before link setup completed")
			}
			disconnect()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("caller was not canceled: %v", err)
			}
			out, err := client.Info(ctx)
			if err != nil || !out.Started || out.Interface != name || out.ExecutionID == "" {
				t.Fatalf("admitted Start did not finish: %+v, %v", out, err)
			}
		})
	}
}

func linkExists(name string) bool {
	return exec.Command("ip", "link", "show", "dev", name).Run() == nil
}

func ifaceMissing(t *testing.T, name string) {
	t.Helper()
	if linkExists(name) {
		t.Fatal("interface should not exist")
	}
}

func expectError(t *testing.T, err error, code string) {
	t.Helper()
	var result *bridge.APIError
	if !errors.As(err, &result) || result.Code != code {
		t.Fatalf("expected %q, got %v", code, err)
	}
}

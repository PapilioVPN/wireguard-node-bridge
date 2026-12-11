package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Run in a disposable network namespace. The outer runner creates it before
// executing the test binary, so the daemon and all link writes are isolated.
func TestLifecycleNative(t *testing.T) {
	binary := os.Getenv("WIREGUARD_NODE_TEST_BINARY")
	if binary == "" {
		t.Skip("set WIREGUARD_NODE_TEST_BINARY and run in a disposable user/network namespace")
	}
	if os.Getenv("WIREGUARD_NATIVE_NAMESPACE") != "1" {
		t.Fatal("run the native fixture in its disposable namespace")
	}
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			name := fmt.Sprintf("pvnwg%d", i)
			client := startNode(t, binary, transport, name)
			peerNS := startPeerNamespace(t)
			near, far := name+"a", name+"b"
			command(t, "", "ip", "link", "add", near, "type", "veth", "peer", "name", far)
			t.Cleanup(func() { _ = exec.Command("ip", "link", "del", near).Run() })
			command(t, "", "ip", "link", "set", far, "netns", strconv.Itoa(peerNS))
			tunnelBase := fmt.Sprintf("10.77.%d", i)
			transit := fmt.Sprintf("198.18.%d", i)
			command(t, "", "ip", "addr", "add", transit+".1/30", "dev", near)
			command(t, "", "ip", "link", "set", near, "up")
			inPeer(t, peerNS, "", "ip", "addr", "add", transit+".2/30", "dev", far)
			inPeer(t, peerNS, "", "ip", "link", "set", far, "up")

			serverKey := command(t, "", "wg", "genkey")
			serverPublic := command(t, serverKey, "wg", "pubkey")
			peerKey := command(t, "", "wg", "genkey")
			peerPublic := command(t, peerKey, "wg", "pubkey")
			port := unusedPort(t)
			req := bridge.StartRequest{
				Interface: name, PrivateKey: serverKey, ListenPort: port, MTU: 1390,
				Addresses: []netip.Prefix{netip.MustParsePrefix(tunnelBase + ".1/24")},
				Peers:     []bridge.Peer{{PublicKey: peerPublic, AllowedIPs: []netip.Prefix{netip.MustParsePrefix(tunnelBase + ".2/32")}}},
			}

			if err := client.ValidateConfig(ctx, req); err != nil {
				t.Fatal(err)
			}
			assertState(t, ctx, client, "stopped")
			command(t, "", "ip", "link", "add", name, "type", "dummy")
			foreignBefore := command(t, "", "ip", "-j", "link", "show", "dev", name)
			_, err := client.Start(ctx, req)
			assertCode(t, err, "interface_conflict")
			if err := client.Stop(ctx, ""); err != nil {
				t.Fatal(err)
			}
			foreignAfter := command(t, "", "ip", "-j", "link", "show", "dev", name)
			if foreignBefore != foreignAfter {
				t.Fatal("management calls changed a foreign link")
			}
			command(t, "", "ip", "link", "del", name)

			before, err := client.Start(ctx, req)
			if err != nil || before.State != "ready" || before.Index == 0 || before.ListenPort != port {
				t.Fatalf("Start = %+v, %v", before, err)
			}
			inPeer(t, peerNS, "", "ip", "link", "add", "pvnpeer", "type", "wireguard")
			inPeer(t, peerNS, peerKey, "wg", "set", "pvnpeer", "private-key", "/dev/stdin",
				"peer", serverPublic, "allowed-ips", tunnelBase+".1/32",
				"endpoint", net.JoinHostPort(transit+".1", strconv.Itoa(int(port))))
			inPeer(t, peerNS, "", "ip", "addr", "add", tunnelBase+".2/24", "dev", "pvnpeer")
			inPeer(t, peerNS, "", "ip", "link", "set", "pvnpeer", "up")
			inPeer(t, peerNS, "", "ping", "-n", "-c", "2", "-i", ".1", "-w", "3", tunnelBase+".1")
			handshake := strings.Fields(command(t, "", "wg", "show", name, "latest-handshakes"))
			if len(handshake) != 2 || handshake[0] != peerPublic || handshake[1] == "0" {
				t.Fatal("no real WireGuard handshake")
			}

			same, err := client.Start(ctx, req)
			if err != nil || same.ExecutionID != before.ExecutionID || same.Index != before.Index {
				t.Fatalf("equal Start created a different execution: %+v, %v", same, err)
			}
			bad := req
			bad.PrivateKey = "invalid"
			_, err = client.Start(ctx, bad)
			assertCode(t, err, "invalid_config")
			still := assertState(t, ctx, client, "ready")
			if still.ExecutionID != before.ExecutionID {
				t.Fatal("invalid Start replaced the active interface")
			}
			inPeer(t, peerNS, "", "ping", "-n", "-c", "2", "-i", ".1", "-w", "3", tunnelBase+".1")
			assertCode(t, client.Stop(ctx, "stale"), "stale_execution")

			occupied, err := net.ListenPacket("udp4", "0.0.0.0:0")
			if err != nil {
				t.Fatal(err)
			}
			defer occupied.Close()
			blocked := req
			blocked.ListenPort = uint16(occupied.LocalAddr().(*net.UDPAddr).Port)
			_, err = client.Start(ctx, blocked)
			assertCode(t, err, "native_error")
			restored := assertState(t, ctx, client, "ready")
			if restored.ExecutionID == before.ExecutionID || restored.ListenPort != port ||
				command(t, "", "wg", "show", name, "peers") != peerPublic {
				t.Fatal("failed replacement did not restore the accepted config and peers")
			}
			if err := client.Stop(ctx, restored.ExecutionID); err != nil {
				t.Fatal(err)
			}
			assertState(t, ctx, client, "stopped")
			if output, err := exec.Command("ip", "link", "show", "dev", name).CombinedOutput(); err == nil {
				t.Fatalf("Stop left the native link: %s", output)
			}

			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			command(t, "", "ip", "link", "del", name)
			assertState(t, ctx, client, "degraded")
			repaired, err := client.Start(ctx, req)
			if err != nil || repaired.ExecutionID == started.ExecutionID ||
				command(t, "", "wg", "show", name, "peers") != peerPublic {
				t.Fatalf("same request did not repair the missing managed link: %+v, %v", repaired, err)
			}
			req.KeepAliveSeconds = 1
			refreshed, err := client.Start(ctx, req)
			if err != nil || refreshed.ExecutionID != repaired.ExecutionID {
				t.Fatalf("lease refresh replaced the execution: %+v, %v", refreshed, err)
			}
			eventually(t, func() bool {
				state, err := client.Status(ctx)
				return err == nil && state.State == "stopped"
			})
		})
	}
}

func startNode(t *testing.T, binary, transport, name string) *bridge.Client {
	t.Helper()
	dir, err := os.MkdirTemp("", name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	httpSocket, grpcSocket := filepath.Join(dir, "http.sock"), filepath.Join(dir, "grpc.sock")
	proc := exec.Command(binary, "-socket", httpSocket, "-grpc-socket", grpcSocket)
	startProcess(t, proc)
	eventually(t, func() bool {
		_, httpErr := os.Stat(httpSocket)
		_, grpcErr := os.Stat(grpcSocket)
		return httpErr == nil && grpcErr == nil
	})
	var client *bridge.Client
	if transport == "grpc" {
		conn, err := grpc.NewClient("unix://"+grpcSocket, grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithDisableRetry())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		client, err = bridge.NewGRPC(conn)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		client, err = bridge.New(httpSocket)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func startPeerNamespace(t *testing.T) int {
	t.Helper()
	proc := exec.Command("unshare", "--net", "sleep", "25")
	startProcess(t, proc)
	start, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	pid := proc.Process.Pid
	eventually(t, func() bool {
		peer, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/net", pid))
		return err == nil && peer != start
	})
	return pid
}

func startProcess(t *testing.T, proc *exec.Cmd) {
	t.Helper()
	var log bytes.Buffer
	proc.Stderr, proc.Stdout = &log, &log
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- proc.Wait() }()
	t.Cleanup(func() {
		_ = proc.Process.Signal(os.Interrupt)
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			_ = proc.Process.Kill()
			<-done
		}
		if t.Failed() && log.Len() != 0 {
			t.Log(log.String())
		}
	})
}

func inPeer(t *testing.T, pid int, input string, args ...string) string {
	t.Helper()
	args = append([]string{"--net=/proc/" + strconv.Itoa(pid) + "/ns/net", "--"}, args...)
	return command(t, input, "nsenter", args...)
}

func command(t *testing.T, input, program string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input + "\n")
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %s: %v: %s", program, strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(out.String())
}

func eventually(t *testing.T, check func() bool) {
	t.Helper()
	for range 175 {
		if check() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("expected native state did not become observable")
}

func assertState(t *testing.T, ctx context.Context, client *bridge.Client, want string) bridge.Status {
	t.Helper()
	got, err := client.Status(ctx)
	if err != nil || got.State != want {
		t.Fatalf("expected state %q: %+v, %v", want, got, err)
	}
	return got
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var api *bridge.APIError
	if !errors.As(err, &api) || api.Code != code {
		t.Fatalf("expected error %q, got %v", code, err)
	}
}

func unusedPort(t *testing.T) uint16 {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	port := conn.LocalAddr().(*net.UDPAddr).Port
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	return uint16(port)
}

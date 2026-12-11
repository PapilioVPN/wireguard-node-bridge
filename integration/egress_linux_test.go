package integration_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestNativeEgressThroughPeer(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			i += 62
			subnet := fmt.Sprintf("10.77.%d", i)
			addr := subnet + ".2:18080"
			client, _ := startNode(t, binary, transport, false, "-egress-url", "http://"+addr+"/status")
			priv := run(t, "", "wg", "genkey")
			peer := run(t, "", "wg", "genkey")
			name := fmt.Sprintf("wgegress%d", i)
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: priv, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}},
				Peers: []bridge.Peer{{ID: "peer", PublicKey: run(t, peer, "wg", "pubkey"),
					AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}}}}
			_, err := client.ProbeEgress(ctx, "")
			expectError(t, err, "invalid_config")
			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			ping, _, ns := startTunnel(t, i, run(t, priv, "wg", "pubkey"), peer, req.Config.ListenPort)
			ping() // Establish the roaming endpoint before dialing from the server side.
			stopServer := remoteEgressServer(t, ns, addr, subnet+".1")
			value, err := client.ProbeEgress(ctx, started.ExecutionID)
			if err != nil || !value.Reachable || value.Device != name || value.HTTPStatus != http.StatusServiceUnavailable ||
				value.ObservedUnix == 0 || value.ElapsedNanoseconds == 0 {
				t.Fatalf("expected the remote peer's HEAD response with the WireGuard source, got %+v: %v", value, err)
			}
			stopServer()
			value, err = client.ProbeEgress(ctx, started.ExecutionID)
			if err != nil || value.Reachable || value.HTTPStatus != 0 || value.Device != name || value.ObservedUnix == 0 {
				t.Fatalf("expected an unreachable sample after closing peer listener, got %+v: %v", value, err)
			}
			run(t, "", "ip", "link", "del", name)
			_, err = client.ProbeEgress(ctx, started.ExecutionID)
			expectError(t, err, "interface_not_started")
		})
	}
}

func TestNativeEgressCapacityAndStop(t *testing.T) {
	binary := nativeBinary(t)
	run(t, "", "ip", "link", "set", "lo", "up")
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			var block, redirected atomic.Bool
			entered := make(chan struct{}, 4)
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodHead {
					t.Error("egress must use HEAD")
				}
				if r.URL.Path != "/probe" {
					redirected.Store(true)
					return
				}
				if block.Load() {
					select {
					case entered <- struct{}{}:
					case <-r.Context().Done():
					}
					<-r.Context().Done()
					return
				}
				http.Redirect(w, r, "/forbidden-redirect", http.StatusFound)
			}))
			defer func() { cancel(); site.Close() }()
			client, _ := startNode(t, binary, transport, false, "-egress-url", site.URL+"/probe", "-egress-device", "lo", "-egress-timeout", "7s")
			req := bridge.StartRequest{Config: bridge.Config{Name: fmt.Sprintf("wgprobestop%d", i), PrivateKey: run(t, "", "wg", "genkey"), ListenPort: udpPort(t)}}
			started, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			out, err := client.ProbeEgress(ctx, started.ExecutionID)
			if err != nil || !out.Reachable || out.HTTPStatus != http.StatusFound || out.Device != "lo" || redirected.Load() {
				t.Fatalf("configured device or redirect policy: %+v, %v, redirected=%v", out, err, redirected.Load())
			}
			block.Store(true)
			done := make(chan error, 4)
			for range 4 {
				go func() {
					_, err := client.ProbeEgress(ctx, started.ExecutionID)
					done <- err
				}()
			}
			for range 4 {
				select {
				case <-entered:
				case <-ctx.Done():
					t.Fatal("four simultaneous probes did not reach the server")
				}
			}
			_, err = client.ProbeEgress(ctx, started.ExecutionID)
			expectError(t, err, "egress_probe_busy")
			stopCtx, stopCancel := context.WithTimeout(ctx, time.Second)
			defer stopCancel()
			if err := client.Stop(stopCtx, started.ExecutionID); err != nil {
				t.Fatalf("waiting on network blocked Stop: %v", err)
			}
			for range 4 {
				select {
				case err := <-done:
					expectError(t, err, "stale_execution")
				case <-stopCtx.Done():
					t.Fatal("Stop did not cancel active probes")
				}
			}
			block.Store(false)
			replacement, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.ProbeEgress(ctx, started.ExecutionID)
			expectError(t, err, "stale_execution")
			out, err = client.ProbeEgress(ctx, replacement.ExecutionID)
			if err != nil || !out.Reachable {
				t.Fatalf("new execution did not regain probe slots: %+v, %v", out, err)
			}
		})
	}
}

func remoteEgressServer(t *testing.T, ns, address, source string) func() {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(t.TempDir(), "listening")
	cmd := exec.Command("nsenter", "--net="+ns, "--", binary, "-test.run=^TestEgressPeerEndpoint$")
	cmd.Env = append(os.Environ(), "WG_NODE_EGRESS_LISTEN="+address, "WG_NODE_EGRESS_SOURCE="+source, "WG_NODE_EGRESS_READY="+ready)
	stop := sync.OnceFunc(launch(t, cmd))
	t.Cleanup(stop)
	wait(t, 3*time.Second, func() bool {
		_, err := os.Stat(ready)
		return err == nil
	})
	return stop
}

func TestEgressPeerEndpoint(t *testing.T) {
	address := os.Getenv("WG_NODE_EGRESS_LISTEN")
	if address == "" {
		t.Skip("child peer fixture")
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	want := os.Getenv("WG_NODE_EGRESS_SOURCE")
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || from != want || r.Method != http.MethodHead || !strings.EqualFold(r.URL.Path, "/status") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}), ReadHeaderTimeout: time.Second}
	if err := os.WriteFile(os.Getenv("WG_NODE_EGRESS_READY"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := server.Serve(listener); err != nil {
		t.Fatal(err)
	}
}

func TestNativeEgressConfiguration(t *testing.T) {
	binary := nativeBinary(t)
	run(t, "", "ip", "link", "set", "lo", "up")
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			disabled, _ := startNode(t, binary, transport, false)
			req := bridge.StartRequest{Config: bridge.Config{Name: fmt.Sprintf("wgnoprobe%d", i), PrivateKey: run(t, "", "wg", "genkey"), ListenPort: udpPort(t)}}
			started, err := disabled.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			_, err = disabled.ProbeEgress(ctx, started.ExecutionID)
			expectError(t, err, "egress_probe_disabled")
			if err := disabled.Stop(ctx, started.ExecutionID); err != nil {
				t.Fatal(err)
			}
			seen := make(chan struct{}, 1)
			site := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen <- struct{}{}
				<-r.Context().Done()
			}))
			defer func() { cancel(); site.Close() }()
			client, _ := startNode(t, binary, transport, false, "-egress-url", site.URL, "-egress-device", "lo", "-egress-timeout", "200ms")
			started, err = client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			out, err := client.ProbeEgress(ctx, started.ExecutionID)
			select {
			case <-seen:
			default:
				t.Fatal("the probe timed out before hitting the fixture")
			}
			if err != nil || out.Reachable || out.HTTPStatus != 0 || time.Duration(out.ElapsedNanoseconds) < 200*time.Millisecond {
				t.Fatalf("expected an unreachable sample when headers miss the configured timeout: %+v, %v", out, err)
			}
		})
	}
}

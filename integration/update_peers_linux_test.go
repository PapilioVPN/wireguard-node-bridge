package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestTargetedPeersNative(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			i += 20
			name, subnet := fmt.Sprintf("wgpatch%d", i), fmt.Sprintf("10.77.%d", i)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			client, socket := startNode(t, binary, transport, false)
			server := run(t, "", "wg", "genkey")
			firstPrivate := run(t, "", "wg", "genkey")
			peer := func(id, key string, suffix int) bridge.Peer {
				return bridge.Peer{ID: id, PublicKey: key,
					AllowedIPs: []netip.Prefix{netip.MustParsePrefix(fmt.Sprintf("%s.%d/32", subnet, suffix))}}
			}
			public := func() string { return run(t, run(t, "", "wg", "genkey"), "wg", "pubkey") }
			a := peer("a", run(t, firstPrivate, "wg", "pubkey"), 2)
			b, c, d := peer("b", public(), 3), peer("c", public(), 4), peer("d", public(), 5)
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: server, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}}, Peers: []bridge.Peer{a}}
			execution, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			ping, _ := tunnel(t, i, run(t, server, "wg", "pubkey"), firstPrivate, req.Config.ListenPort)
			ping()
			rxTx := peerValues(t, name, a.PublicKey, "transfer")
			handshake := peerValues(t, name, a.PublicKey, "latest-handshakes")
			if rxTx == "0 0" || handshake == "0" {
				t.Fatal("data-plane proof missing")
			}
			up := func(p bridge.Peer) bridge.PeerChange { return bridge.PeerChange{Peer: p} }
			del := func(id string) bridge.PeerChange { return bridge.PeerChange{Peer: bridge.Peer{ID: id}, Remove: true} }

			out, err := client.UpdatePeer(ctx, execution.ExecutionID, up(b))
			expectSync(t, out, err, 1, 0, 0)
			checkRoster(t, name, a.PublicKey, b.PublicKey)
			duplicatePrefix := b
			duplicatePrefix.AllowedIPs = a.AllowedIPs
			_, err = client.UpdatePeer(ctx, execution.ExecutionID, up(duplicatePrefix))
			expectError(t, err, "invalid_config")
			bad := b
			bad.PublicKey = "invalid"
			excluded, err := client.UpdatePeer(ctx, execution.ExecutionID, up(bad))
			expectSync(t, excluded, err, 0, 0, 0)
			if !slices.Equal(excluded.ExcludedPeers, []string{b.ID}) {
				t.Fatalf("malformed upsert was not explicitly excluded: %+v", excluded)
			}
			checkRoster(t, name, a.PublicKey, b.PublicKey)
			canceled, disconnect := context.WithCancel(ctx)
			disconnect()
			if _, err := client.UpdatePeersChunked(canceled, execution.ExecutionID, [][]bridge.PeerChange{{up(c)}}); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled chunked request = %v", err)
			}
			checkRoster(t, name, a.PublicKey, b.PublicKey)

			rename := b
			rename.ID = "renamed"
			out, err = client.UpdatePeers(ctx, execution.ExecutionID, []bridge.PeerChange{del(b.ID), up(rename)})
			expectSync(t, out, err, 0, 0, 0)
			out, err = client.UpdatePeersChunked(ctx, execution.ExecutionID,
				[][]bridge.PeerChange{{up(c)}, {del(rename.ID), up(d)}})
			expectSync(t, out, err, 2, 0, 1)
			checkRoster(t, name, a.PublicKey, c.PublicKey, d.PublicKey)
			if peerValues(t, name, a.PublicKey, "transfer") != rxTx ||
				peerValues(t, name, a.PublicKey, "latest-handshakes") != handshake {
				t.Fatal("targeted updates touched the existing tunnel peer")
			}
			if transport == "http" {
				// Raw bridge caller intentionally does not send a final frame.
				code := sendChunkFrames(t, ctx, socket, execution.ExecutionID, chunkFrame{Index: 0, Changes: []bridge.PeerChange{del(c.ID)}})
				if code != http.StatusBadRequest {
					t.Fatalf("missing final chunk = %d", code)
				}
				checkRoster(t, name, a.PublicKey, c.PublicKey, d.PublicKey)
				code = sendChunkFrames(t, ctx, socket, execution.ExecutionID,
					chunkFrame{Index: 1, Changes: []bridge.PeerChange{del(d.ID)}},
					chunkFrame{Index: 0, Changes: []bridge.PeerChange{up(b)}},
					chunkFrame{Index: 2, Last: true})
				if code != http.StatusOK {
					t.Fatalf("complete reordered chunks = %d", code)
				}
				checkRoster(t, name, a.PublicKey, b.PublicKey, c.PublicKey)
			}
			observed, err := client.Info(ctx)
			if err != nil || observed.ExecutionID != execution.ExecutionID || observed.Index != execution.Index {
				t.Fatalf("partial update replaced execution: %+v %v", observed, err)
			}
		})
	}
}

type chunkFrame struct {
	ExecutionID string              `json:"execution_id"`
	Index       uint32              `json:"index"`
	Last        bool                `json:"last"`
	Changes     []bridge.PeerChange `json:"changes"`
}

func sendChunkFrames(t *testing.T, ctx context.Context, socket, id string, frames ...chunkFrame) int {
	t.Helper()
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	for _, f := range frames {
		f.ExecutionID = id
		if err := encoder.Encode(f); err != nil {
			t.Fatal(err)
		}
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/v1/peers/update/chunks", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-ndjson")
	res, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode
}

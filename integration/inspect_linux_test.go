package integration_test

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestNativeManagementReads(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			i += 76
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			client, _ := startNode(t, binary, transport, false, "-peer-sample-interval", "5s")
			priv, peer := run(t, "", "wg", "genkey"), run(t, "", "wg", "genkey")
			public := run(t, priv, "wg", "pubkey")
			peerPublic := run(t, peer, "wg", "pubkey")
			spare := run(t, run(t, "", "wg", "genkey"), "wg", "pubkey")
			name, subnet := fmt.Sprintf("wginspect%d", i), fmt.Sprintf("10.77.%d", i)
			addr := netip.MustParsePrefix(subnet + ".1/24")
			mtu := uint16(1420)
			psk := run(t, "", "wg", "genpsk")
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: priv, PresharedKey: psk,
				MTU: &mtu, Addresses: []netip.Prefix{addr}}, Peers: []bridge.Peer{
				{ID: "z", PublicKey: spare, AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".3/32")}},
				{ID: "a", PublicKey: peerPublic, AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}},
				{ID: "excluded", PublicKey: "malformed"},
			}}
			checked, err := client.ValidateConfig(ctx, req)
			if err != nil || checked.InterfaceName != name || checked.PublicKey != public || checked.ListenPort != 51820 ||
				checked.EligiblePeers != 2 || !slices.Equal(checked.ExcludedPeers, []string{"excluded"}) || hasLink(t, name) {
				t.Fatalf("validation changed native state or disagreed with fresh Start: %+v %v", checked, err)
			}
			invalid := req
			invalid.Routing = &bridge.Routing{Policy: &bridge.PolicyRoute{Table: 254, Priority: 4}}
			_, err = client.ValidateConfig(ctx, invalid)
			expectError(t, err, "invalid_config")
			invalid = req
			invalid.Config.PrivateKey = "bad-key"
			_, err = client.ValidateConfig(ctx, invalid)
			expectError(t, err, "invalid_config")
			_, err = client.InspectInterface(ctx, strings.Repeat("1", 32))
			expectError(t, err, "interface_not_started")
			_, err = client.ListPeers(ctx, strings.Repeat("1", 32), bridge.PeerPageRequest{})
			expectError(t, err, "interface_not_started")

			req.Config.ListenPort = udpPort(t)
			req.Config.PresharedKey = "" // The test peer uses the default handshake.
			started, err := client.Start(ctx, req)
			if err != nil || !slices.Equal(started.ExcludedPeers, checked.ExcludedPeers) {
				t.Fatalf("start disagreed with validation: %+v %v", started, err)
			}
			id := started.ExecutionID
			observed, err := client.InspectInterface(ctx, id)
			if err != nil || observed.PublicKey != public || observed.ListenPort != req.Config.ListenPort || observed.MTU != uint32(mtu) ||
				!slices.Contains(observed.Addresses, addr) || observed.FirewallMark != 0 {
				t.Fatalf("initial actual configuration: %+v %v", observed, err)
			}
			ping, _ := tunnel(t, i, public, peer, req.Config.ListenPort)
			ping()
			foreign := run(t, run(t, "", "wg", "genkey"), "wg", "pubkey")
			changed := netip.MustParsePrefix(subnet + ".8/32")
			run(t, "", "wg", "set", name, "peer", foreign, "allowed-ips", subnet+".9/32", "peer", spare, "allowed-ips", changed.String())
			nativeRX, nativeTX := readPeerTransfer(t, name, peerPublic)
			first, err := client.ListPeers(ctx, id, bridge.PeerPageRequest{Limit: 1})
			if err != nil || first.ObservedUnixNano == 0 || first.NextAfter != "a" || len(first.Peers) != 1 {
				t.Fatalf("first page: %+v %v", first, err)
			}
			row := first.Peers[0]
			if row.ID != "a" || row.PublicKey != peerPublic || !row.Online || row.EndpointIP != fmt.Sprintf("198.18.%d.2", i) ||
				row.EndpointPort == 0 || row.LastHandshakeUnix == 0 || row.NativeTraffic.UplinkBytes != nativeTX || row.NativeTraffic.DownlinkBytes != nativeRX {
				t.Fatalf("active peer observation did not match the real tunnel: %+v", row)
			}
			second, err := client.ListPeers(ctx, id, bridge.PeerPageRequest{After: first.NextAfter, Limit: 1})
			if err != nil || second.ObservedUnixNano != first.ObservedUnixNano || second.NextAfter != "" || len(second.Peers) != 1 ||
				second.Peers[0].ID != "z" || second.Peers[0].Online || second.Peers[0].LastHandshakeUnix != 0 ||
				!slices.Equal(second.Peers[0].AllowedIPs, []netip.Prefix{changed}) {
				t.Fatalf("second page must share the sample and observe the native prefix: %+v %v", second, err)
			}
			_, err = client.ListPeers(ctx, id, bridge.PeerPageRequest{Limit: 257})
			expectError(t, err, "invalid_config")
			end, err := client.ListPeers(ctx, id, bridge.PeerPageRequest{After: "z"})
			if err != nil || end.Peers == nil || len(end.Peers) != 0 || end.NextAfter != "" {
				t.Fatalf("end page: %+v %v", end, err)
			}
			traffic, err := client.PeerTraffic(ctx, id, "a", false)
			if err != nil || len(traffic) != 1 || traffic[0].Traffic != row.NativeTraffic {
				t.Fatalf("listing consumed traffic or observed different counters: %+v %v", traffic, err)
			}
			if _, err := client.UpdatePeer(ctx, id, bridge.PeerChange{Peer: bridge.Peer{ID: "a"}, Remove: true}); err != nil {
				t.Fatal(err)
			}
			after, err := client.ListPeers(ctx, id, bridge.PeerPageRequest{})
			if err != nil || after.ObservedUnixNano == first.ObservedUnixNano || len(after.Peers) != 1 || after.Peers[0].ID != "z" {
				t.Fatalf("peer change must invalidate the view immediately, and exclude foreign peers: %+v %v", after, err)
			}

			newPort := udpPort(t)
			newAddr := netip.MustParsePrefix("fd12:3456::1/64")
			run(t, "", "wg", "set", name, "listen-port", strconv.Itoa(int(newPort)), "fwmark", "0x42")
			run(t, "", "ip", "link", "set", name, "mtu", "1380")
			run(t, "", "ip", "addr", "add", newAddr.String(), "dev", name)
			current, err := client.InspectInterface(ctx, id)
			if err != nil || current.PublicKey != public || current.ListenPort != newPort || current.MTU != 1380 || current.FirewallMark != 0x42 ||
				!slices.Contains(current.Addresses, addr) || !slices.Contains(current.Addresses, newAddr) {
				t.Fatalf("inspect replayed stale requested values instead of reading the kernel: %+v %v", current, err)
			}
			if err := client.Stop(ctx, id); err != nil {
				t.Fatal(err)
			}
			next, err := client.Start(ctx, req)
			if err != nil || next.ExecutionID == id {
				t.Fatalf("new execution: %+v %v", next, err)
			}
			_, err = client.InspectInterface(ctx, id)
			expectError(t, err, "stale_execution")
			_, err = client.ListPeers(ctx, id, bridge.PeerPageRequest{})
			expectError(t, err, "stale_execution")
			run(t, "", "ip", "link", "del", name)
			run(t, "", "ip", "link", "add", name, "type", "wireguard")
			defer run(t, "", "ip", "link", "del", name)
			_, err = client.InspectInterface(ctx, next.ExecutionID)
			expectError(t, err, "interface_not_started")
			_, err = client.ListPeers(ctx, next.ExecutionID, bridge.PeerPageRequest{})
			expectError(t, err, "interface_not_started")
		})
	}
}

func readPeerTransfer(t *testing.T, name, publicKey string) (uint64, uint64) {
	t.Helper()
	out := peerValues(t, name, publicKey, "transfer")
	var rx, tx uint64
	if _, err := fmt.Sscan(out, &rx, &tx); err != nil {
		t.Fatal(err)
	}
	return rx, tx
}

package integration_test

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestNativeRoutingThroughPeer(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			// The forwarding flag is shared by the disposable namespace.
			run(t, "", "sysctl", "-qw", "net.ipv4.ip_forward=0")
			ctx, cancel := context.WithTimeout(t.Context(), 24*time.Second)
			defer cancel()
			i += 70
			client, _ := startNode(t, binary, transport, false)
			targetNS, onHost, onTarget := routingTarget(t, i)
			transit, subnet, dest := fmt.Sprintf("198.51.%d", i), fmt.Sprintf("10.77.%d", i), fmt.Sprintf("203.0.113.%d", i)
			in := fmt.Sprintf("wgrouting%d", i)
			priv, peer := run(t, "", "wg", "genkey"), run(t, "", "wg", "genkey")
			req := bridge.StartRequest{Config: bridge.Config{Name: in, PrivateKey: priv, ListenPort: udpPort(t),
				Addresses: []netip.Prefix{netip.MustParsePrefix(subnet + ".1/24")}},
				Peers: []bridge.Peer{{ID: "peer", PublicKey: run(t, peer, "wg", "pubkey"),
					AllowedIPs: []netip.Prefix{netip.MustParsePrefix(subnet + ".2/32")}}}}
			policy := &bridge.PolicyRoute{Table: uint32(20000 + i), Priority: uint32(19000 + i), Gateway: netip.MustParseAddr(transit + ".2")}
			intent := bridge.Routing{EgressInterface: onHost, Masquerade: true, Policy: policy}
			req.Routing = &intent
			_, err := client.Start(ctx, req)
			expectError(t, err, "ipv4_forwarding_disabled")
			if run(t, "", "sysctl", "-n", "net.ipv4.ip_forward") != "0" || hasLink(t, in) {
				t.Fatal("rejected start changed host forwarding or created a link")
			}
			run(t, "", "sysctl", "-qw", "net.ipv4.ip_forward=1")
			filter := fmt.Sprintf("guard%d", i)
			run(t, "", "nft", "add", "table", "inet", filter)
			t.Cleanup(func() { _ = exec.Command("nft", "delete", "table", "inet", filter).Run() })
			run(t, "", "nft", "add", "chain", "inet", filter, "forward", "{", "type", "filter", "hook", "forward", "priority", "filter", ";", "policy", "accept", ";", "}")
			before := run(t, "", "nft", "list", "table", "inet", filter)
			req.Routing = nil
			plain, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			req.Routing = &intent
			table := strconv.Itoa(int(policy.Table))
			priority := strconv.Itoa(int(policy.Priority))
			run(t, "", "ip", "route", "add", "default", "via", transit+".2", "dev", onHost, "table", table)
			foreign := run(t, "", "ip", "route", "show", "table", table)
			_, err = client.Start(ctx, req)
			expectError(t, err, "routing_conflict")
			info, err := client.Info(ctx)
			if err != nil || info.ExecutionID != plain.ExecutionID || run(t, "", "ip", "route", "show", "table", table) != foreign {
				t.Fatalf("conflict changed prior execution or foreign route: %+v %v", info, err)
			}
			run(t, "", "ip", "route", "del", "default", "table", table)
			run(t, "", "ip", "rule", "add", "pref", priority, "to", "198.51.100.96/32", "lookup", "main")
			_, err = client.Start(ctx, req)
			expectError(t, err, "routing_conflict")
			run(t, "", "ip", "rule", "del", "pref", priority)

			started, err := client.Start(ctx, req)
			if err != nil || started.Routing == nil || started.Routing.Policy == nil || *started.Routing.Policy != *policy || started.Routing.EgressInterface != onHost || !started.Routing.Masquerade {
				t.Fatalf("routing start: %+v, %v", started, err)
			}
			attached, err := client.Start(ctx, req)
			if err != nil || !attached.Attached || attached.ExecutionID != started.ExecutionID {
				t.Fatalf("equal healthy routing must attach: %+v %v", attached, err)
			}
			tableName := "pvn_wg_" + started.ExecutionID
			rules := run(t, "", "nft", "-j", "list", "table", "ip", tableName)
			if !strings.Contains(rules, `"masquerade"`) || !strings.Contains(rules, `"iif"`) || !strings.Contains(rules, `"oif"`) {
				t.Fatal("NAT does not match both managed ingress and selected egress")
			}
			if selected := run(t, "", "ip", "rule", "show"); !strings.Contains(selected, "iif "+in+" lookup "+table) {
				t.Fatalf("input policy not installed: %s", selected)
			}
			serverKey := run(t, priv, "wg", "pubkey")
			ping, _, peerNS := startTunnel(t, i, serverKey, peer, req.Config.ListenPort)
			ping()
			inNS(t, peerNS, "wg", "set", "wgpeer", "peer", serverKey, "allowed-ips", subnet+".1/32,"+dest+"/32")
			inNS(t, peerNS, "ip", "route", "add", dest+"/32", "dev", "wgpeer")
			addr := dest + ":18080"
			stopNAT := remoteEgressServer(t, targetNS, addr, transit+".1")
			assertRoutedHTTP(t, peerNS, addr)
			stopNAT()
			// Locally sourced packets going to the same egress must not be NATed.
			run(t, "", "ip", "addr", "add", transit+".10/32", "dev", onHost)
			run(t, "", "ip", "route", "add", dest+"/32", "via", transit+".2", "dev", onHost)
			inNS(t, targetNS, "ip", "route", "add", transit+".10/32", "dev", onTarget)
			stopForeign := remoteEgressServer(t, targetNS, addr, transit+".10")
			if status := run(t, "", "curl", "--noproxy", "*", "--interface", transit+".10", "-sSI", "-o", "/dev/null", "-w", "%{http_code}", "--max-time", "2", "http://"+addr+"/status"); status != "503" {
				t.Fatalf("unrelated egress traffic was altered: HTTP %s", status)
			}
			stopForeign()
			run(t, "", "ip", "route", "del", dest+"/32")

			// A failed replacement must recreate the prior managed routing, not
			// lose it or keep the failed configuration's generation alive.
			bad := bridge.PolicyRoute{Table: policy.Table, Priority: policy.Priority, Gateway: netip.MustParseAddr("192.0.2.1")}
			broken := intent
			broken.Policy = &bad
			req.Routing = &broken
			_, err = client.Start(ctx, req)
			expectError(t, err, "routing_failed")
			recovered, err := client.Info(ctx)
			if err != nil || !recovered.Started || recovered.ExecutionID == started.ExecutionID || recovered.Routing == nil || recovered.Routing.Policy == nil || *recovered.Routing.Policy != *policy {
				t.Fatalf("prior policy was not restored: %+v, %v", recovered, err)
			}
			assertNFTAbsent(t, tableName)
			if err := client.Stop(ctx, recovered.ExecutionID); err != nil {
				t.Fatal(err)
			}
			assertNFTAbsent(t, "pvn_wg_"+recovered.ExecutionID)
			assertPolicyAbsent(t, in, table)

			// On-link policy egress without NAT preserves the original peer IP.
			inNS(t, targetNS, "ip", "route", "add", subnet+".2/32", "via", transit+".1", "dev", onTarget)
			noNAT := bridge.Routing{EgressInterface: onHost, Policy: &bridge.PolicyRoute{Table: policy.Table, Priority: policy.Priority}}
			req.Routing = &noNAT
			plain, err = client.Start(ctx, req)
			if err != nil || plain.Routing == nil || plain.Routing.Masquerade || plain.Routing.Policy == nil || plain.Routing.Policy.Gateway.IsValid() {
				t.Fatalf("on-link policy without NAT: %+v %v", plain, err)
			}
			// Renew the remote endpoint after recreating the server interface.
			inNS(t, peerNS, "wg", "set", "wgpeer", "peer", serverKey, "remove")
			inNS(t, peerNS, "wg", "set", "wgpeer", "peer", serverKey, "allowed-ips", subnet+".1/32,"+dest+"/32", "endpoint", fmt.Sprintf("198.18.%d.1:%d", i, req.Config.ListenPort))
			ping()
			remoteEgressServer(t, targetNS, addr, subnet+".2")
			assertRoutedHTTP(t, peerNS, addr)
			assertNFTAbsent(t, "pvn_wg_"+plain.ExecutionID)
			if err := client.Stop(ctx, plain.ExecutionID); err != nil {
				t.Fatal(err)
			}
			assertPolicyAbsent(t, in, table)
			if run(t, "", "nft", "list", "table", "inet", filter) != before || run(t, "", "sysctl", "-n", "net.ipv4.ip_forward") != "1" {
				t.Fatal("the engine changed the foreign firewall or host forwarding flag")
			}
		})
	}
}

func routingTarget(t *testing.T, id int) (string, string, string) {
	t.Helper()
	proc := exec.Command("unshare", "--net", "sleep", "50")
	t.Cleanup(launch(t, proc))
	ns := fmt.Sprintf("/proc/%d/ns/net", proc.Process.Pid)
	parent, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	wait(t, 3*time.Second, func() bool { path, err := os.Readlink(ns); return err == nil && path != parent })
	near, far := fmt.Sprintf("rtv%da", id), fmt.Sprintf("rtv%db", id)
	run(t, "", "ip", "link", "add", near, "type", "veth", "peer", "name", far)
	t.Cleanup(func() { _ = exec.Command("ip", "link", "del", near).Run() })
	run(t, "", "ip", "link", "set", far, "netns", strconv.Itoa(proc.Process.Pid))
	run(t, "", "ip", "addr", "add", fmt.Sprintf("198.51.%d.1/30", id), "dev", near)
	run(t, "", "ip", "link", "set", near, "up")
	inNS(t, ns, "ip", "addr", "add", fmt.Sprintf("198.51.%d.2/30", id), "dev", far)
	inNS(t, ns, "ip", "addr", "add", fmt.Sprintf("203.0.113.%d/32", id), "dev", far)
	inNS(t, ns, "ip", "link", "set", far, "up")
	return ns, near, far
}

func inNS(t *testing.T, ns string, args ...string) string {
	t.Helper()
	return run(t, "", "nsenter", append([]string{"--net=" + ns, "--"}, args...)...)
}

func assertRoutedHTTP(t *testing.T, ns, addr string) {
	t.Helper()
	status := inNS(t, ns, "curl", "--noproxy", "*", "-sSI", "-o", "/dev/null", "-w", "%{http_code}", "--max-time", "3", "http://"+addr+"/status")
	if status != "503" {
		t.Fatalf("routed peer HEAD did not arrive from the expected source: HTTP %s", status)
	}
}

func assertNFTAbsent(t *testing.T, table string) {
	t.Helper()
	if err := exec.Command("nft", "list", "table", "ip", table).Run(); err == nil {
		t.Fatalf("owned nft table %s was left behind", table)
	}
}

func assertPolicyAbsent(t *testing.T, ingress, table string) {
	t.Helper()
	if got := run(t, "", "ip", "rule", "show"); strings.Contains(got, "iif "+ingress+" lookup "+table) {
		t.Fatalf("owned rule was left behind: %s", got)
	}
	out, _ := exec.Command("ip", "route", "show", "table", table).Output()
	if len(out) != 0 {
		t.Fatalf("owned policy route was left behind: %s", out)
	}
}

func hasLink(t *testing.T, name string) bool {
	t.Helper()
	return exec.Command("ip", "link", "show", "dev", name).Run() == nil
}

func TestNativeRoutingPreservesReplacementObjects(t *testing.T) {
	binary := nativeBinary(t)
	run(t, "", "sysctl", "-qw", "net.ipv4.ip_forward=1")
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			i += 72
			client, _ := startNode(t, binary, transport, false)
			_, egress, _ := routingTarget(t, i)
			name := fmt.Sprintf("wgrouting%d", i)
			gw := fmt.Sprintf("198.51.%d.2", i)
			metric := strconv.Itoa(i)
			run(t, "", "ip", "route", "add", "default", "via", gw, "dev", egress, "metric", metric)
			t.Cleanup(func() {
				_ = exec.Command("ip", "route", "del", "default", "via", gw, "dev", egress, "metric", metric).Run()
			})
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: run(t, "", "wg", "genkey"),
				ListenPort: udpPort(t), Addresses: []netip.Prefix{netip.MustParsePrefix(fmt.Sprintf("10.77.%d.1/24", i))}},
				Routing: &bridge.Routing{Masquerade: true}}
			first, err := client.Start(ctx, req)
			if err != nil || first.Routing == nil || first.Routing.EgressInterface != egress || first.Routing.Policy != nil {
				t.Fatalf("default egress without a policy route: %+v %v", first, err)
			}
			tableName := "pvn_wg_" + first.ExecutionID
			run(t, "", "nft", "flush", "chain", "ip", tableName, "postrouting")
			repaired, err := client.Start(ctx, req)
			if err != nil || repaired.Attached || repaired.ExecutionID == first.ExecutionID {
				t.Fatalf("missing owned NAT rule was treated as healthy: %+v %v", repaired, err)
			}
			assertNFTAbsent(t, tableName)
			policy := &bridge.PolicyRoute{Table: uint32(20000 + i), Priority: uint32(19000 + i), Gateway: netip.MustParseAddr(gw)}
			req.Routing.Policy = policy
			active, err := client.Start(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			tableName = "pvn_wg_" + active.ExecutionID
			table, priority := strconv.Itoa(int(policy.Table)), strconv.Itoa(int(policy.Priority))
			run(t, "", "nft", "delete", "table", "ip", tableName)
			run(t, "", "nft", "add", "table", "ip", tableName)
			t.Cleanup(func() { _ = exec.Command("nft", "delete", "table", "ip", tableName).Run() })
			run(t, "", "nft", "add", "chain", "ip", tableName, "foreign")
			run(t, "", "ip", "route", "replace", "default", "via", gw, "dev", egress, "table", table, "proto", "static")
			run(t, "", "ip", "rule", "del", "pref", priority, "iif", name, "lookup", table, "protocol", "242")
			run(t, "", "ip", "rule", "add", "pref", priority, "iif", name, "lookup", table, "protocol", "static")
			t.Cleanup(func() { _ = exec.Command("ip", "rule", "del", "pref", priority).Run() })
			if err := client.Stop(ctx, active.ExecutionID); err != nil {
				t.Fatal(err)
			}
			if s := run(t, "", "nft", "list", "table", "ip", tableName); !strings.Contains(s, "chain foreign") {
				t.Fatalf("Stop removed a replacement table: %s", s)
			}
			if r := run(t, "", "ip", "-details", "route", "show", "table", table); !strings.Contains(r, "proto static") {
				t.Fatalf("Stop removed a replacement route: %s", r)
			}
			if r := run(t, "", "ip", "-details", "rule", "show"); !strings.Contains(r, priority+":") || !strings.Contains(r, "lookup "+table+" proto static") {
				t.Fatalf("Stop removed a replacement rule: %s", r)
			}
		})
	}
}

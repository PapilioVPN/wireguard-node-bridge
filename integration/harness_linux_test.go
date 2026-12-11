package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func nativeBinary(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("WG_NODE_TEST_BINARY")
	if binary == "" {
		t.Skip("run scripts/ci/native-test.sh with the Node binary")
	}
	if os.Getenv("WG_NODE_NATIVE") != "1" {
		t.Fatal("run the native fixture in its disposable namespace")
	}
	return binary
}

func startNode(t *testing.T, binary, transport string, delay bool, settings ...string) (*bridge.Client, string) {
	t.Helper()
	client, socket, _ := launchNode(t, binary, transport, delay, settings...)
	return client, socket
}

func launchNode(t *testing.T, binary, transport string, delay bool, settings ...string) (*bridge.Client, string, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "pvnwg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	httpSocket, rpcSocket := filepath.Join(dir, "http.sock"), filepath.Join(dir, "grpc.sock")
	args := []string{binary, "-socket", httpSocket, "-grpc-socket", rpcSocket}
	args = append(args, settings...)
	if delay {
		args = append([]string{"strace", "-qq", "-f", "-o", filepath.Join(dir, "native.trace"),
			"-e", "trace=sendmsg,sendto", "-e", "inject=sendmsg,sendto:delay_enter=125ms"}, args...)
	}
	stop := sync.OnceFunc(launch(t, exec.Command(args[0], args[1:]...)))
	t.Cleanup(stop)
	wait(t, 6*time.Second, func() bool {
		_, h := os.Stat(httpSocket)
		_, g := os.Stat(rpcSocket)
		return h == nil && g == nil
	})
	var client *bridge.Client
	if transport == "grpc" {
		conn, err := grpc.NewClient("unix://"+rpcSocket, grpc.WithTransportCredentials(insecure.NewCredentials()),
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
	return client, httpSocket, stop
}

func launch(t *testing.T, proc *exec.Cmd) func() {
	t.Helper()
	var log bytes.Buffer
	proc.Stderr, proc.Stdout = &log, &log
	proc.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = proc.Wait(); close(done) }()
	return func() {
		_ = syscall.Kill(-proc.Process.Pid, syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-proc.Process.Pid, syscall.SIGKILL)
			<-done
		}
		if t.Failed() && log.Len() > 0 {
			t.Log(log.String())
		}
	}
}

func tunnel(t *testing.T, id int, serverKey, peerPrivate string, port uint16) (func(), func(int)) {
	t.Helper()
	ping, send, _ := startTunnel(t, id, serverKey, peerPrivate, port)
	return ping, send
}

func startTunnel(t *testing.T, id int, serverKey, peerPrivate string, port uint16) (func(), func(int), string) {
	t.Helper()
	proc := exec.Command("unshare", "--net", "sleep", "55")
	t.Cleanup(launch(t, proc))
	ns := fmt.Sprintf("/proc/%d/ns/net", proc.Process.Pid)
	original, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	wait(t, 3*time.Second, func() bool {
		link, err := os.Readlink(ns)
		return err == nil && link != original
	})
	near, far := fmt.Sprintf("wgv%da", id), fmt.Sprintf("wgv%db", id)
	run(t, "", "ip", "link", "add", near, "type", "veth", "peer", "name", far)
	t.Cleanup(func() { _ = exec.Command("ip", "link", "del", near).Run() })
	run(t, "", "ip", "link", "set", far, "netns", strconv.Itoa(proc.Process.Pid))
	transit, subnet := fmt.Sprintf("198.18.%d", id), fmt.Sprintf("10.77.%d", id)
	run(t, "", "ip", "addr", "add", transit+".1/30", "dev", near)
	run(t, "", "ip", "link", "set", near, "up")
	peer := func(data string, args ...string) string {
		t.Helper()
		return run(t, data, "nsenter", append([]string{"--net=" + ns, "--"}, args...)...)
	}
	peer("", "ip", "addr", "add", transit+".2/30", "dev", far)
	peer("", "ip", "link", "set", far, "up")
	peer("", "ip", "link", "add", "wgpeer", "type", "wireguard")
	peer(peerPrivate, "wg", "set", "wgpeer", "private-key", "/dev/stdin", "peer", serverKey,
		"allowed-ips", subnet+".1/32", "endpoint", net.JoinHostPort(transit+".1", strconv.Itoa(int(port))))
	peer("", "ip", "addr", "add", subnet+".2/24", "dev", "wgpeer")
	peer("", "ip", "link", "set", "wgpeer", "up")
	return func() {
			t.Helper()
			peer("", "ping", "-n", "-c", "2", "-i", ".1", "-w", "3", subnet+".1")
		}, func(port int) {
			t.Helper()
			peer("", "bash", "-c", `printf asymmetric > "/dev/udp/$1/$2"`, "wg-fixture",
				subnet+".1", strconv.Itoa(port))
		}, ns
}

func run(t *testing.T, input, program string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input + "\n")
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %v failed: %v", program, args, err)
	}
	return strings.TrimSpace(string(out))
}

func wait(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("expected native observation did not occur")
}

func udpPort(t *testing.T) uint16 {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	return uint16(conn.LocalAddr().(*net.UDPAddr).Port)
}

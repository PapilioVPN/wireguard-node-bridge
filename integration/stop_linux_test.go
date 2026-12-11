package integration_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func TestStopAndInfoNative(t *testing.T) {
	binary := nativeBinary(t)
	for i, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			name := fmt.Sprintf("wgstop%d", i)
			client, _ := startNode(t, binary, transport, false)
			before, err := client.Info(ctx)
			if err != nil || before.Started || before.NodeVersion == "" || before.WireGuardToolsVersion != "" {
				t.Fatalf("idle Info = %+v, %v", before, err)
			}
			req := bridge.StartRequest{Config: bridge.Config{Name: name, PrivateKey: run(t, "", "wg", "genkey"),
				ListenPort: udpPort(t)}}
			first, err := client.Start(ctx, req)
			if err != nil || !first.Started || first.WireGuardToolsVersion != strings.Fields(run(t, "", "wg", "--version"))[1] {
				t.Fatalf("started diagnostics = %+v, %v", first, err)
			}
			dead, disconnect := context.WithCancel(ctx)
			disconnect()
			if err := client.Stop(dead, first.ExecutionID); !errors.Is(err, context.Canceled) || !linkExists(name) {
				t.Fatalf("cancel before Stop admission changed link or error: %v", err)
			}
			if err := client.Stop(ctx, first.ExecutionID); err != nil || linkExists(name) {
				t.Fatalf("Stop did not remove the owned link: %v", err)
			}
			if err := client.Stop(ctx, first.ExecutionID); err != nil {
				t.Fatalf("Stopped retry failed: %v", err)
			}
			stopped, err := client.Info(ctx)
			if err != nil || stopped.Started || stopped.ExecutionID != "" || stopped.WireGuardToolsVersion != "" {
				t.Fatalf("stopped diagnostics = %+v, %v", stopped, err)
			}
			second, err := client.Start(ctx, req)
			if err != nil || second.ExecutionID == first.ExecutionID {
				t.Fatalf("restart = %+v, %v", second, err)
			}
			expectError(t, client.Stop(ctx, first.ExecutionID), "stale_execution")
			if !linkExists(name) {
				t.Fatal("stale Stop deleted newer execution")
			}

			run(t, "", "ip", "link", "del", name)
			run(t, "", "ip", "link", "add", name, "type", "dummy")
			t.Cleanup(func() { _ = exec.Command("ip", "link", "del", name).Run() })
			if err := client.Stop(ctx, second.ExecutionID); err != nil || !strings.Contains(
				run(t, "", "ip", "-d", "link", "show", "dev", name), "dummy") {
				t.Fatalf("Stop touched the unrelated replacement link: %v", err)
			}
		})
	}
}

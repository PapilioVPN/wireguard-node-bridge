# Contributing to WireGuard Node Bridge

Build and verify the client as an independent module with the minimum Go
version declared in **go.mod**.

```bash
export GOWORK=off
go mod tidy -diff
go vet ./...
go test -race -count=1 ./...
```

The only public package is
**github.com/PapilioVPN/wireguard-node-bridge/bridge**. The gRPC connection
passed to **NewGRPC** is owned by the caller. HTTP socket connections are
owned by **New**; **CloseIdleConnections** releases idle connections.

On Linux, point the integration runner at an exact WireGuard Node binary.
The runner creates a disposable user/network namespace. It requires kernel
WireGuard, user namespaces, **ip**, **wg**, **ping**, **nsenter**, and
**unshare**.

```bash
bash scripts/ci/native-test.sh /tmp/wireguard-node
```

The test drives both transports, verifies a real handshake and tunneled
traffic, and checks startup failure, ownership, attach, recovery and Stop.
Regenerate the private bindings from the byte-identical Node schema
using **bash scripts/ci/generate-grpc.sh**.

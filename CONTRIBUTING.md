# Contributing to WireGuard Node Bridge

The sole public package is
**github.com/PapilioVPN/wireguard-node-bridge/bridge**. Use **New** for
HTTP and **NewGRPC** for a caller-owned gRPC connection. Validate the module
with the minimum Go in **go.mod** and set **GOWORK=off**.

```bash
go mod tidy -diff
go vet ./...
go test -race -count=1 ./...
```

For native acceptance, pass an absolute WireGuard Node binary to the
integration runner. It requires a Linux kernel with WireGuard, user
namespaces, and **ip**, **wg**, **ping**, **nsenter**, **unshare**, and
**strace**. It tests HTTP and gRPC with transient network namespaces and
uses a delay on native sends only for the cancellation fixture.

```bash
bash scripts/ci/native-test.sh /tmp/wireguard-node
```

The versioned WireGuard schema must match the Node copy byte for byte.
Regenerate its private bindings using **bash scripts/ci/generate-grpc.sh**.

The same fixture verifies **Info** and **Stop** before and after Start.
Use the active execution ID from Info when invoking Stop.

**SyncPeers** takes a complete roster scoped to an execution ID. Its
integration case verifies that an unrelated peer retains its real handshake
and counters when the roster changes.

The targeted-peer integration case exercises **UpdatePeer**,
**UpdatePeers**, and **UpdatePeersChunked**. These operations preserve
peers outside the batch. A complete replacement is **SyncPeers**.

**InterfaceTraffic** reads or resets byte deltas for an execution. The
integration fixture sends one-way UDP through the native tunnel so that
the two named directions cannot be accidentally swapped.

## Release

Checks downloads the exact companion Node archive recorded in
`scripts/ci/node-release.txt` (tag, commit, SHA-256). It compares the
versioned schema, exercises both live transports and builds a standalone Go
module from the README example.

Run Publish Go module on main with the tag, the successful Checks run ID for
that commit, and release notes. After publishing, the workflow resolves the tag in a clean client module
with no replacement and runs the README example. To repeat that check:

```bash
fixture=$(mktemp -d)
bash scripts/ci/native-fixture.sh "$fixture"
bash scripts/ci/check-consumer.sh "$fixture/wireguard-node/bin/wireguard-node" v1.0.0
```

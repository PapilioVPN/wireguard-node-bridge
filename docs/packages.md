# Packages and connection

The public Go package is `github.com/PapilioVPN/wireguard-node-bridge/bridge`
and requires Go 1.26.12 or newer. It is an independent Go module. WireGuard
Node owns the kernel operations and private wire contract. The Bridge does
not require a Go workspace or import the daemon implementation.

## Use a release

```sh
go get github.com/PapilioVPN/wireguard-node-bridge/bridge@v1.0.0
```

The first release is verified with WireGuard Node v1.0.0 on both private
transports.

## Use a local checkout

In the caller's Go module, point the WireGuard Bridge requirement at the
local checkout. Run `go mod tidy` after adding the import.

```sh
go mod edit -require=github.com/PapilioVPN/wireguard-node-bridge@v0.0.0
go mod edit -replace=github.com/PapilioVPN/wireguard-node-bridge=/absolute/path/to/wireguard-node-bridge
```

## HTTP

Use `bridge.New` with the absolute path to the Node's private HTTP socket.
The client reuses connections and supports concurrent calls. Close idle HTTP
connections when the client is no longer needed.

## gRPC

Use the separate gRPC Unix socket. The caller owns the connection and
closes it when finished.

```go
conn, err := grpc.NewClient("unix:///run/wireguard-node/node-grpc.sock",
    grpc.WithTransportCredentials(insecure.NewCredentials()))
if err != nil {
    return err
}
defer conn.Close()
client, err := bridge.NewGRPC(conn)
```

The gRPC credentials above apply only to the private Unix socket. Access is
controlled by filesystem ownership and permissions. Do not copy this example
to a TCP endpoint. Both transports expose the same typed operations and return
`bridge.APIError` for Node error codes. Use an execution ID returned by `Start`
or `Info` for calls that address the running interface.

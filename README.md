<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN WireGuard Node Bridge">
  </picture>
  <h1>WireGuard Node Bridge</h1>
  <p lang="en">A Go library for connecting to WireGuard Node.</p>
  <p align="center">
    <strong lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</strong> ·
    <a href="README.fa.md" lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</a> ·
    <a href="README.ru.md" lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</a> ·
    <a href="README.zh-CN.md" lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</a>
  </p>
</div>

## Installation

In your Go module, with Go 1.26.11 or newer, use a local checkout of WireGuard Node Bridge. There is no published tag yet.

```sh
go mod edit -require=github.com/PapilioVPN/wireguard-node-bridge@v0.0.0
go mod edit -replace=github.com/PapilioVPN/wireguard-node-bridge=/absolute/path/to/wireguard-node-bridge
```

## Usage Example

Run this example against a disposable Node. It reads the execution status without creating or changing an interface.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/PapilioVPN/wireguard-node-bridge/bridge"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := bridge.New(os.Getenv("WIREGUARD_NODE_SOCKET"))
	if err != nil {
		log.Fatal(err)
	}
	defer client.CloseIdleConnections()

	info, err := client.Info(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Node version: %s\nInterface started: %t\n", info.NodeVersion, info.Started)
}
```

Add the example to your module, run `go mod tidy`, then run:

```sh
WIREGUARD_NODE_SOCKET=/absolute/path/to/node.sock go run .
```

The output shows the Node version and whether it is running an interface. The [connection guide](docs/packages.md) covers the separate gRPC socket.

## Documentation

[Packages and connection](docs/packages.md) covers both transports, connection ownership, and Node errors.

## Contributors

Read the [contributing guide](CONTRIBUTING.md) to work on WireGuard Node Bridge.

## License

[GNU General Public License version 3](LICENSE)

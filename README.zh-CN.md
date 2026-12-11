<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN WireGuard Node Bridge">
  </picture>
  <h1>WireGuard Node Bridge</h1>
  <p lang="zh-CN">用于连接 WireGuard Node 的 Go 库。</p>
  <p align="center">
    <a href="README.md" lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</a> ·
    <a href="README.fa.md" lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</a> ·
    <a href="README.ru.md" lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</a> ·
    <strong lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</strong>
  </p>
</div>

## 安装

在 Go 1.26.11 或更高版本的模块中使用 WireGuard Node Bridge 的本地检出。当前尚未发布公开标签。

```sh
go mod edit -require=github.com/PapilioVPN/wireguard-node-bridge@v0.0.0
go mod edit -replace=github.com/PapilioVPN/wireguard-node-bridge=/absolute/path/to/wireguard-node-bridge
```

## 使用示例

请在测试 Node 上运行此示例。它只读取运行状态，不会创建或修改接口。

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

将示例添加到模块，执行 `go mod tidy`，然后运行：

```sh
WIREGUARD_NODE_SOCKET=/absolute/path/to/node.sock go run .
```

输出包含 Node 版本和接口是否正在运行。[连接指南](docs/packages.md)介绍独立的 gRPC 套接字。

## 文档

[软件包与连接](docs/packages.md)介绍两种传输方式、连接所有权和 Node 错误。

## 参与贡献

参与 WireGuard Node Bridge 开发前请阅读[贡献指南](CONTRIBUTING.md)。

## 许可证

[GNU General Public License version 3](LICENSE)

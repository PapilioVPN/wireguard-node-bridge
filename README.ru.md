<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN WireGuard Node Bridge">
  </picture>
  <h1>WireGuard Node Bridge</h1>
  <p lang="ru">Библиотека Go для подключения к WireGuard Node.</p>
  <p align="center">
    <a href="README.md" lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</a> ·
    <a href="README.fa.md" lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</a> ·
    <strong lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</strong> ·
    <a href="README.zh-CN.md" lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</a>
  </p>
</div>

## Установка

В своём модуле Go версии 1.26.11 или новее используйте локальную копию WireGuard Node Bridge. Публичный тег пока не выпущен.

```sh
go mod edit -require=github.com/PapilioVPN/wireguard-node-bridge@v0.0.0
go mod edit -replace=github.com/PapilioVPN/wireguard-node-bridge=/absolute/path/to/wireguard-node-bridge
```

## Пример использования

Запустите пример на тестовом Node. Он только читает состояние и не создаёт и не изменяет интерфейс.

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

Добавьте пример в свой модуль, выполните `go mod tidy`, затем запустите:

```sh
WIREGUARD_NODE_SOCKET=/absolute/path/to/node.sock go run .
```

Пример выводит версию Node и состояние интерфейса. Отдельный сокет gRPC описан в [руководстве по подключению](docs/packages.md).

## Документация

[Пакеты и подключение](docs/packages.md) описывают оба транспорта, владение соединением и ошибки Node.

## Участие в разработке

Перед началом работы прочтите [руководство для участников](CONTRIBUTING.md).

## Лицензия

[GNU General Public License version 3](LICENSE)

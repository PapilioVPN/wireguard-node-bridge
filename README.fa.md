<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN WireGuard Node Bridge">
  </picture>
  <h1>WireGuard Node Bridge</h1>
  <p lang="fa" dir="rtl">کتابخانهٔ Go برای اتصال به WireGuard Node.</p>
  <p align="center">
    <a href="README.md" lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</a> ·
    <strong lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</strong> ·
    <a href="README.ru.md" lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</a> ·
    <a href="README.zh-CN.md" lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</a>
  </p>
</div>

<div dir="rtl" lang="fa">

## نصب

در ماژول Go خود، با Go 1.26.11 یا جدیدتر، از یک کپی محلی WireGuard Node Bridge استفاده کنید. هنوز تگ عمومی منتشر نشده است.

```sh
go mod edit -require=github.com/PapilioVPN/wireguard-node-bridge@v0.0.0
go mod edit -replace=github.com/PapilioVPN/wireguard-node-bridge=/absolute/path/to/wireguard-node-bridge
```

## نمونهٔ استفاده

نمونه را روی یک Node آزمایشی اجرا کنید. فقط وضعیت اجرا را می‌خواند و رابطی نمی‌سازد یا تغییر نمی‌دهد.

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

نمونه را به ماژول اضافه کنید، `go mod tidy` را اجرا کنید و سپس دستور زیر را بزنید.

```sh
WIREGUARD_NODE_SOCKET=/absolute/path/to/node.sock go run .
```

خروجی نسخهٔ Node و فعال بودن رابط را نشان می‌دهد. برای سوکت جداگانهٔ gRPC، [راهنمای اتصال](docs/packages.md) را ببینید.

## مستندات

[راهنمای پکیج‌ها و اتصال](docs/packages.md) هر دو مسیر ارتباطی، مالکیت اتصال و خطاهای Node را توضیح می‌دهد.

## مشارکت

برای مشارکت در WireGuard Node Bridge، [راهنمای مشارکت](CONTRIBUTING.md) را بخوانید.

## مجوز

[GNU General Public License version 3](LICENSE)

</div>

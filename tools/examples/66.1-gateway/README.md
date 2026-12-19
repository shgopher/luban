# 66.1-gateway：长连接网关

[66.1 长连接网关](../../../v2/L4-组件与技术/66-即时通信与音视频/66.1-长连接网关.md) 的配套代码（Go + WebSocket + Redis）。

## 原理版（纯标准库，不依赖 Redis / WebSocket）

```bash
cd tools/examples/66.1-gateway/code
go run ../principle/main.go
```

`principle/main.go` 用约 40 行内存模拟「本机连接 → 本地缓存 → 共享路由表」三级查找与主动失效，输出见 `raw/linux-docker-principle.txt`（远程 Ubuntu 24.04.1 / Docker 29.10.2 的 `alpine` 容器里运行）。

## 生产版（真实网关 + Redis 8.10.2）

```bash
cd tools/examples/66.1-gateway/code
go mod download
go build -o /tmp/gw661/bin/gw661 ./cmd/gateway
go build -o /tmp/gw661/bin/wsclient ./cmd/wsclient
go build -o /tmp/gw661/bin/exp661 ./cmd/exp
go build -o /tmp/gw661/bin/principle ../principle/main.go
```

在 Ubuntu 24.04.1 + Docker 29.10.2 的远程机器上，用 `golang:1.27.1-bookworm` 容器构建，用 `redis:8.10.2` 容器起路由表，两台网关容器（`--network host`）监听 18081 / 18082。完整可抄命令、回显与失败路径见正文「生产版」一节；原始输出在：

- `raw/linux-docker-verify.txt`：一次性票据、跨网关投递、重放 401、离线 offline、限速 429、stale 路由、drain 迁移。
- `raw/linux-docker-principle.txt`：原理版输出。
- 其余 `raw/a-*`、`b-*`、`c-*`、`d-*`、`e-*`、`f-*`、`g-verify.txt` 是 2026-11-21 在 macOS 15.6 / arm64 / Go 1.27.1 / Redis 8.10.2 上的压测与验证原始输出。

`internal/` 是网关内核，`scripts/` 是 macOS 压测脚本，`raw/` 是原始输出。

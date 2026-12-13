# 30.5 原理版：最小 sidecar 的超时 / 重试 / 染色

对应正文：`v2/L2-架构风格/30-微服务/30.5-Service-Mesh与Sidecar.md` 的「原理版」小节。

## 跑法

前置：Go 1.24+（本机实测 1.27.1 darwin/arm64；远程实测 1.24.5 linux/amd64），只用标准库。

```bash
go vet ./...      # 0
go run .          # 三次请求：/fast、/flaky、/slow
```

## 这个程序在证明什么

- `newBiz` 那段是业务服务：只有 `/fast` `/slow` `/flaky` 三个路径的业务响应，**没有超时、重试、染色代码**。
- `mesh` 那个 `httptest.Server` 是 sidecar：客户端只访问它，它再转发给业务服务；`50ms` 超时、`2` 次尝试、`x-mesh-attempt` 头都只写在代理里。
- 判据看状态与尝试次数，不看毫秒数（毫秒会漂）：

| 路径 | 结果 | 说明 |
|---|---|---|
| `/fast` | 第 1 次尝试 200 | 正常路径 |
| `/flaky` | 第 1 次超时、第 2 次 200 | 重试发生在代理里，业务服务毫无察觉 |
| `/slow` | 两次都超时 → 503 | 重试救不了持续慢，需要熔断 |

## 真实输出

- `raw-local.txt`：本机 macOS / Apple M1 / Go 1.27.1。
- `raw-remote.txt`：远程 Ubuntu 24.04.1 / 内核 6.8.0-48-generic / x86_64 / Go 1.24.5（仅新建 `/tmp/luban305-sidecar-20261213` 并放入源码，未删除任何远程对象）。
- `raw.txt`：两次输出的合并留档。

两端状态码、尝试次数逐字一致；总耗时因机器与端口不同而浮动（1–4ms / 51–52ms / 102–103ms），正文只引用状态与次数，不用毫秒做判据。

## 三种形态的选型判据

`decision/main.go` 是一个 13 行小程序，`go run .` 输出两行（见 `decision/raw.txt`）：

```text
SDK
Sidecar
```

分别对应「6 个服务、单一 Go → SDK」与「3 种语言、12 个服务 → Sidecar」。

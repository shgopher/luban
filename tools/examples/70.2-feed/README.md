# 70.2-feed：Feed 流的拉取与混合

[70.2 Feed 流架构](../../../v2/L4-组件与技术/70-内容与社交/70.2-Feed流架构.md) 的配套代码（Go + Redis + MySQL）。

```bash
cd tools/examples/70.2-feed/code
go mod download
go run ./cmd/principle    # 纯 Go，40 行跑通推 / 拉 / 推拉结合与双游标（不需要 Redis / MySQL）
go run ./cmd/paging       # offset vs (score,id) 双游标翻页 A/B（纯 Go）
go run ./cmd/mixrt        # 多路召回 → 过滤 → 混排的 P50/P99（纯 Go）
go run ./cmd/contentdb    # 内容正排批量回查（MySQL 127.0.0.1:13392，库 ch70_2）
go run ./cmd/zsetcursor   # Redis ZSET 真实游标翻页（Redis 127.0.0.1:16392）
go run ./cmd/zsetmem      # 收件箱 ZSET 内存账（Redis 127.0.0.1:16392）
```

六个命令对应：原理版（推 / 拉 / 推拉结合 + 双游标）、翻页方式、多路召回与混排、内容库批量回查、ZSet 游标、ZSet 内存。`principle` / `paging` / `mixrt` 无外部依赖；其余依赖 Redis 8.10.2（端口 16392）与 MySQL 8.4（端口 13392），连接参数见各 `main.go` 顶部；`scripts/redis-evidence.sh load|trim` 采集 Redis 侧证据（先 `load` 再 `zsetcursor`，最后 `trim`）。

`raw/` 是 2026-12-18 在远程 Ubuntu 24.04.1 LTS 的 Docker 容器（golang:1.27.1-bookworm、redis:8.10.2、mysql:8.4.13，1 vCPU 共享主机）里真实跑出的输出：
`principle.txt`、`paging-ab.txt`、`mixrt-p99.txt`、`mysql-content.txt`、`mysql-explain.txt`、`redis-cursor-go.txt`、`redis-memory.txt`、`redis-cli-evidence.txt`、`redis-cli-trim.txt`、`redis-cli-copyable.txt`、`go-build.txt`、`env.txt`。
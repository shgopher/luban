# 65.4-config：四层配置覆盖、组合矩阵与 PostgreSQL 生产版

[65.4 定制化与版本管理](../../../v2/L4-组件与技术/65-多租户SaaS/65.4-定制化与版本管理.md) 的配套代码。

| 路径 | 内容 | 跑法 |
|---|---|---|
| `config/main.go` | 原理版一：四层 map 逐层覆盖 + 来源追踪 + 五类 fail-closed 校验 + 迁移链 + 旧平台拒绝加载 | `go run ./config` |
| `matrix/main.go` | 原理版二：可达组合（平台版本 × 配置上限 × 数据区间）的版本矩阵 | `go run ./matrix` |
| `prod/main.go` | 生产版：pgx v5.7.2 连接 PostgreSQL 16，事务 + 行锁迁移、追加式修订、回滚与审计 | 见下 |
| `prod/schema.sql` | 两张表、`config_version >= 3` 的 CHECK 约束、只追加触发器 | 由 `prod/main.go` 读取执行 |
| `raw/config-output.txt` | 原理版一在 `golang:1.27.1-bookworm` 的原始回显 | — |
| `raw/matrix-output.txt` | 原理版二在同一容器的原始回显 | — |
| `raw/prod-output.txt` | 生产版在远程 Ubuntu + Docker 的完整原始回显 | — |

根目录 `config-output.txt`、`matrix-output.txt`、`prod-output.txt` 与 `raw/` 中对应文件内容一致。

## 跑法：原理版

前置：Go 1.24+（实测用 `golang:1.27.1-bookworm`，`go version go1.27.1 linux/amd64`）。

```bash
go run ./config
go run ./matrix
```

## 跑法：生产版 PostgreSQL 16

前置：装有 Docker 的 Linux 机器（实测远程 Ubuntu 24.04.1 LTS，Docker 29.10.2，1 核 / 1968 MB）。

```bash
docker network create luban654-net
docker run -d --rm --name luban654-pg --network luban654-net \
  -e POSTGRES_USER=luban -e POSTGRES_PASSWORD=luban -e POSTGRES_DB=luban \
  postgres:16-alpine
# 等日志出现 database system is ready to accept connections
docker run --rm --network luban654-net -v "$PWD":/app -w /app \
  -e DATABASE_URL="postgres://luban:luban@luban654-pg:5432/luban?sslmode=disable" \
  golang:1.27.1-bookworm bash -lc 'go mod download && go run .'
# 清理
docker rm -f luban654-pg
docker network rm luban654-net
```

实测环境回显：`PostgreSQL 16.16 on x86_64-pc-linux-musl, compiled by gcc (Alpine 15.2.0) 15.2.0, 64-bit`。

浮动说明：`raw/prod-output.txt` 里的时间戳、连接耗时与审计表时间列每次运行会变；版本号、错误码（`23514` 为 CHECK 拒绝、`P0001` 为触发器拒绝）与修订计数（4 条）应保持不变。
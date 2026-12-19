# 65.5-plan：租户灰度的分层、分批与路由

[65.5 租户级灰度发布](../../../v2/L4-组件与技术/65-多租户SaaS/65.5-租户级灰度发布.md) 的配套代码。

| 路径 | 内容 | 跑法 |
|---|---|---|
| `principle/main.go` | 4 个租户 × 2 个用户，同一把 FNV-1a 桶函数，对比按用户切与按租户切 | `go run ./principle` |
| `split/main.go` | 200 个租户 × 40 用户，对比按用户切与按租户切的流量与租户内分裂 | `go run ./split` |
| `plan/main.go` | 1000 个租户按 tier 分层、按桶号排批次，算每批影响面 | `go run ./plan` |
| `production/` | 真实 nginx 1.26 租户路由配置与验证脚本 | `cd production && sh run.sh`（需要 Docker） |

Go 程序在 `golang:1.27.1-bookworm` 中实跑；随机种子固定，输出可复现。原始输出在 `raw/go.txt`，生产版 nginx 的原始输出在 `raw/production.txt`。

生产版验证环境：Ubuntu 24.04.1、Docker 29.10.2、`nginx:1.26-alpine`（容器内 `nginx/1.26.3`）。`run.sh` 退出时用 trap 清理自己创建的三个容器、网络和映射文件改动；容器名固定为 `655-v1` / `655-v2` / `655-edge`，网络名 `luban655-net`。
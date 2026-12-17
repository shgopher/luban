# 58.6 架构设计流程与三原则 · 示例区

对应正文：[58.6 架构设计流程与三原则](../../../v2/L5-工程效能/58-架构治理/58.6-架构设计流程与三原则.md)

## 目录

- `principle/main.go`：45 行 Go（不含空行），把三种方案按「数优点」与「硬门槛 + 优先级」各选一遍。
- `production/`：Nginx 1.27.5 + 3 个 Go 静态后端，演示轮询 / 加权轮询 / ip_hash、三条失败路径与可退。
  - `backend/main.go`、`backend/Dockerfile`：Go 1.27.1 编译、`FROM scratch` 的极简后端（报告自己是谁 + 内存 session）。
  - `nginx.conf`、`conf/*.conf`：主配置与四份 `upstream` 配置（基线 / 加权 / ip_hash / 错误重试策略）。
  - `run.sh`、`swap.sh`、`rollback.sh`、`probe.sh`、`cleanup.sh`：一键起、换、退、探、清。
- `raw/`：全部真实回显（远程 Ubuntu 24.04.1 LTS + Docker 29.10.2）。

## 怎么跑

原理版（远程 Docker，`golang:1.27.1-bookworm`）：

```bash
cd principle
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . ; go version; GO111MODULE=off go run main.go'
```

生产版（Docker，`nginx:1.27-alpine` + `luban586-backend:1.0`）：

```bash
cd production
./run.sh                 # 构建后端、建 luban586-net、起 backend-a/b/c 与 nginx（端口 18086）
./probe.sh 6             # 基线轮询：A B C A B C
./swap.sh app-weighted.conf && ./probe.sh 8
./swap.sh app-iphash.conf && rm -f /tmp/jar && ./probe.sh 4 /tmp/jar
docker stop backend-a && ./probe.sh 6 && docker start backend-a
./swap.sh app-broken.conf || true   # nginx -t 拦截并自动恢复
./rollback.sh
./cleanup.sh             # 删除本轮容器 / 网络 / 镜像
```

## 真实输出

| 文件 | 内容 |
|---|---|
| `raw/principle.txt` | Go 1.27.1 原理版输出：方法一选 A（总分 23），方法二淘汰 A、选 C |
| `raw/production-env.txt` | Ubuntu 24.04.1 LTS / Linux 6.8.0-48-generic / Docker 29.10.2 / nginx 1.27.5 / Go 1.27.1 |
| `raw/production-run.txt` | 基线轮询 6 次：A B C A B C，日志 `up=... ust=200` |
| `raw/production-weighted.txt` | 加权 2:1:1，8 次：A B C A A B C A（A 4 次、B/C 各 2 次） |
| `raw/production-iphash.txt` | ip_hash 同 IP 固定 C；带 cookie：NEW → HIT → HIT → HIT |
| `raw/production-failure1.txt` | 停 backend-a：轮询 + 重试仍全 200，日志 `up=172.22.0.2:8080, 172.22.0.3:8080 ust=504, 200`；恢复并等过 5s 后 A 重新加入 |
| `raw/production-failure2.txt` | 误配 `proxy_next_upstream http_500`：停 backend-a 后 1/3 请求 504 Gateway Time-out |
| `raw/production-failure3.txt` | ip_hash 下停掉粘住的 backend-c：自动切到 B，但同一 cookie 全部 `session=MISS` |
| `raw/production-rollback.txt` | 坏配置被 `nginx -t` 拦截（退出码 1）且服务照常；加权配置回退到轮询 |
| `raw/production-cleanup.txt` | 清理后容器 / 镜像 / 网络 / 目录计数全为 0 |

## 说明

- `worker_processes 1` 是为了让演示的轮询顺序可逐行核对；生产可改为 `auto`，轮询仍生效，但每个 worker 各自维护轮询游标，前几次请求可能落在同一台。
- 后端 session 只存在进程内存里，重启即丢；真实系统应把 session 放到 Redis 等共享存储。
- 数字和环境以 `raw/` 为准；换机器 / 换 Docker 版本后 IP 端会变（如 `172.22.0.x`），计数与判定不变。

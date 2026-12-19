# 76.4-risk-control：风控与反欺诈的级联决策

对应书稿：[76.4 风控与反欺诈](../../../v2/L4-组件与技术/76-金融核心架构/76.4-风控与反欺诈.md)。

| 子目录 | 回答的问题 | 跑法 |
|---|---|---|
| `code/principle/` | 原理版：名单 → 限额 → 行为规则怎么「命中即止」、原因码怎么叠加 | `go run ./principle` |
| `code/prod/` | 生产版：Redis 8.10.2 里用 Lua 原子扣减日/月限额，含并发、重试、日切、补偿 | `go run ./prod -redis=luban764-redis:6379` |

## 真实输出

- `raw/principle.txt`：原理版 7 笔交易的逐笔决策。
- `raw/prod.txt`：生产版 6 组场景的真实输出（并发非原子 / 原子 Lua / 幂等重试 / 日切 / 白名单边界与复核不占额 / 补偿回滚）。

## 跑法（先起 Redis 8.10.2，再进 Go 1.27.1 容器）

```bash
cd tools/examples/76.4-risk-control

docker network create luban764-net
docker run -d --name luban764-redis --network luban764-net redis:8.10.2

docker run --rm --network luban764-net -v "$PWD:/src" -w /src/code \
  golang:1.27.1-bookworm sh -c \
  'go mod download && go run ./principle && go run ./prod -redis=luban764-redis:6379'
```

`prod` 默认连接 `127.0.0.1:6379` 的 db 15，并在每组场景开始前 `FLUSHDB`——只用专用演示容器，别指向共享 Redis。

## 环境与浮动说明

- 实测环境：Ubuntu 24.04 x86_64 远程服务器，Docker 镜像 `redis:8.10.2`（`Redis server v=8.10.2`）与 `golang:1.27.1-bookworm`（`go1.27.1 linux/amd64`），客户端库 `github.com/redis/go-redis/v9 v9.24.1`。
- 输出里只有 `TTL=172800s` 这类时间值会随执行瞬间抖动（剩余秒数），其余计数、原因码、金额逐次一致（连续两次 `diff` 相同）。
- 失败路径 A 用「10 个 goroutine 全部读完再一起写」把丢更新做成确定性现象，便于复现；真实线上是低概率并发撞车。
- 动手验证后清理：`docker rm -f luban764-redis && docker network rm luban764-net`。
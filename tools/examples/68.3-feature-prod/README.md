# 68.3-feature-prod：Redis 7.4.12 + 流式聚合，把准实时特征预计算成读

[68.3 实时特征与决策](../../../v2/L4-组件与技术/68-风控/68.3-实时特征与决策.md) 的生产版配套代码。一条最小但完整的链路：

- 聚合 worker：消费交易事件，用一段 Lua 脚本在 Redis 里原子维护事件时间的 5 分钟滑动窗口（ZSET 存原始事件，字符串 key 存 `笔数,金额,updated_at`，`EX 3600`）；
- 决策服务：请求里只做一个 `GET`，10ms 超时；把窗口金额折算成风险值后与离线、实时两档平均打分；
- 失败路径：Redis 超时 `degraded=timeout`、key 缺失 `degraded=missing`、`updated_at` 落后超过 30 秒 `degraded=stale`，都降级只用两档；
- 两个开关：`cfg:nrt_enabled=0` 整档关闭（`degraded=nrt_disabled`），`cfg:nrt_dryrun=1` 只读不参与打分（`degraded=dryrun`，日志记 `shadow nrt`）。

## 复跑

本机需要 Docker，且本地已有（或能拉取）`redis:7.4.12-alpine` 与 `golang:1.27.1-bookworm`：

```bash
bash run-remote.sh
```

脚本做的事：起网络 `luban683-net`、起 Redis（关持久化 `--save "" --appendonly no`、限制 `--maxmemory 128mb --maxmemory-policy volatile-lru`、容器 `--memory 256m`）、跑 `gofmt -l .` / `go vet ./...` / `go run . -addr luban683-redis:6379`。跑完手动清理：

```bash
docker rm -f luban683-redis
docker network rm luban683-net
```

## 远程验证结果

环境：Ubuntu 24.04.1 LTS（Linux 6.8.0-48-generic x86_64）/ Docker 29.10.2 / 1 核 1968MB。完整回显见 [raw/01-prod-remote.txt](raw/01-prod-remote.txt)，环境与清理回显见 [raw/00-env-remote.txt](raw/00-env-remote.txt)、[raw/02-cleanup-remote.txt](raw/02-cleanup-remote.txt)。

`gofmt -l .` 无输出、`go vet ./...` 通过；`redis_version:7.4.12`。关键结果：

| 步骤 | 结果 |
|---|---|
| 聚合 6 条事件（5 条在 [0,300] + 1 条 ts=600 未来事件） | `GET feat:nrt:v2:u1:tx300 = 5,1500,300`，未来事件未计入 |
| 正常决策 u1（off=0.30, rt=0.50, nrt=1500/2000=0.75） | `score=0.517 verdict=拦截 degraded=none latency=0.07ms` |
| 失败 A：Redis 卡死超时，无降级 | `10.6ms` 后报 `i/o timeout`，请求失败 |
| 失败 A：有降级 | `score=0.400 verdict=放行 degraded=timeout`（墙钟 49.31ms，宿主机 load 10–17 放大） |
| 失败 B：新用户 key 缺失 | `score=0.400 verdict=放行 degraded=missing latency=0.64ms`；若 nil 当 0 会变 0.267 |
| 失败 C：`updated_at` 落后 260s > 30s | `score=0.400 verdict=放行 degraded=stale latency=0.15ms` |
| 可退 1：`cfg:nrt_enabled=0` | `degraded=nrt_disabled`，`score=0.400`；恢复后回到 `0.517` 拦截 |
| 可退 2：`cfg:nrt_dryrun=1` | `degraded=dryrun`，`shadow nrt=0.750`，打分只用两档 |

## 边界

- Redis 只是可重算的特征缓存，不是事实源；账务、计费等不能丢的数据不能用 `--save "" --appendonly no`。
- 只适合秒到分钟级小窗口；窗口跨天或状态很大应换 Flink 这类有状态流处理。
- 线上应为多副本/集群、按延迟预算配超时与重试；单容器只为跑清语义。

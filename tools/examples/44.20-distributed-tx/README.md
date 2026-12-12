# 44.20-distributed-tx：2PC、Percolator 与补偿事务的可跑现场

对应正文：[44.20 分布式事务的实现：两阶段提交、Percolator、补偿事务](../../../v2/L4-组件与技术/44-数据库/44.20-分布式事务的实现.md)。

三层演示，彼此独立可跑：

| 层 | 文件 | 跑法 | 回答什么 |
|---|---|---|---|
| 2PC 原理 | `code/2pc-sim.go` | `GOFLAGS=-p=1 go run code/2pc-sim.go` | 协调者崩溃后参与者停在 prepared |
| Percolator 原理 | `principle/main.go` | `GOFLAGS=-p=1 go run principle/main.go` | 主键决定、读者前滚/回滚、锁 TTL |
| 生产版（真实 KV） | `code/main.go` + `code/run.sh` | `bash code/run.sh` | 同一协议落到 Redis 上的真实回显、崩溃注入、TTL 到期、失败路径、dry-run |
| 补偿事务原理 | `code/saga-sim.go` | `GOFLAGS=-p=1 go run code/saga-sim.go` | Saga 补偿顺序与幂等命中 |

## 环境与版本

- 本机 macOS / Apple M1 / Go 1.27，Docker Desktop 29.9.2。
- 生产版用 `redis:7.4-alpine`（容器内 Redis 7.4.12），容器名 `luban4420-redis`，映射端口 `33220`；Go 客户端 `github.com/redis/go-redis/v9 v9.7.3`（`code/go.mod` 钉死）。
- 远程 `189.24.91.75` 的 SSH 握手在本轮多次出现 `kex_exchange_identification: Connection reset` / `Connection timed out during banner exchange`，本地镜像拉取 Docker Hub 也遇到 TLS 握手超时；因此 XA 在真实 MySQL 上的实验**未做**，正文已标「未验证 + 缺什么条件」，没有拿模拟代码冒充实测。

## 跑法

```bash
cd tools/examples/44.20-distributed-tx
GOFLAGS=-p=1 go run code/2pc-sim.go
GOFLAGS=-p=1 go run principle/main.go
GOFLAGS=-p=1 go run code/saga-sim.go

docker run -d --name luban4420-redis -p 33220:6379 redis:7.4-alpine
bash code/run.sh       # 需要本地 Redis 在 33220 端口；换端口：ADDR=127.0.0.1:xxxx bash code/run.sh
```

`code/run.sh` 不会删除任何 Redis key；所有 key 自带 4–60 秒 TTL，实验结束自然过期。要完全不写，用 `DRY_RUN=1 bash code/run.sh`。

## 真实输出与读数

原始回显在 `raw/`：`2pc-sim-2026-12-13.txt`、`principle-go-run-2026-12-13.txt`、`saga-sim-2026-12-13.txt`、`production-run-2026-12-13.txt`。

生产版关键几行：

```text
PREWRITE ok txn=T200 primary=acct:2 keys=[acct:1 acct:2] ttl=20s
COMMIT-PRIMARY ok txn=T200 primary=acct:2 ts=100（提交记录与删锁一步完成）
READ acct:1：遇到锁 txn=T200 primary=acct:2
RESOLVE T200：commit 处理 2 个键（主键锁 TTL=-2ns）
READ acct:1 = 扣100（commitTS=100）
FAILPOINT：写者在此退出，模拟进程崩溃（锁留在 Redis 等 TTL）
BLOCKED：主键锁还在，决定未出；读者不能自己猜
TTL acct:2 = -2ns
READ acct:1 = <旧值>（没有提交记录，data 里的临时值不外泄）
ERROR 写写冲突：acct:1 上已有锁
ERROR 连接 Redis 127.0.0.1:33999 失败：dial tcp 127.0.0.1:33999: connect: connection refused
DRY-RUN 结束：未向 Redis 写入任何 key
```

读数要点：

- `TTL=-2ns` 里的 `-2` 是 Redis 表示「key 不存在」的固定返回值，`ns` 是纳秒；不是时长，也不是「还剩 2 纳秒」。
- 场景 2 的 `RC=3` 是写者在 failpoint 处 `os.Exit(3)` 的退出码，模拟进程崩溃；此时读者看到主键锁还在，只能阻塞。
- 等 5 秒后主键锁 TTL 到期，Redis 自动删键；没有提交记录，读者回滚，`data` 里的临时值始终不可见。
- 场景 4 里主键提交记录先落地，即便写者不再处理从键，读者也能前滚并读到 `扣300`。
- 失败路径覆盖：不是锁持有者、写写冲突、Redis 不可达；可退开关是 `DRY_RUN=1`。

## 边界与浮动

- 时间戳 `ts` 由命令行传入，不是 TSO 分配；这套代码不实现快照读与冲突检测。
- `SMEMBERS` 取事务登记的键适合演示；真实系统要用索引结构，不能依赖遍历。
- 数据键的 60 秒过期是简化版 GC；真实系统按版本链与活跃事务决定何时回收。
- 脚本里 `sleep 5` 对应 4 秒 TTL；如果你改小 TTL，注意探测时刻必须在到期之后。

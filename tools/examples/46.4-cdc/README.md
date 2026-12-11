# 46.4 CDC（变更数据捕获）示例包

对应正文：[46.4 CDC（变更数据捕获）](../../../v2/L4-组件与技术/46-数据架构/46.4-CDC.md)

两层演示，分开跑，互不依赖：

| 目录 | 层 | 依赖 | 跑法 |
|---|---|---|---|
| `go/` | 原理版：轮询丢中间态 / 日志重放 / 快照位点 / 至少一次 + 幂等 | 只要 Go | `cd go && go run .` |
| `stack/` | 生产版：MySQL 8.0.46 + Kafka 3.7.0 + Debezium Connect 2.7.3 | Docker | `cd stack && docker compose up -d --wait && ./run.sh all` |
| `consumer/` | 下游消费者：按主键 upsert，回放两遍证明幂等 | Go + 上面那套栈 | `cd consumer && go run .` |

## 原理版

```bash
cd go
go run .
```

输出（macOS / Apple M1 / Go 1.27.1，完整回显见 `../.cache/principle.out`）：

```text
== A. 查询型（每 5 秒轮询 updated_at）==
  轮询 t=10s  1002: paid → shipped
  轮询共观测到 1 次状态迁移（每行只留最终态）

== B. 日志型（按位点重放，每条都交付）==
  事件 pos=1 t=0s 1001: created
  ...（共 6 条）

== C. 快照 + 增量：位点对齐 vs 从 0 重放 ==
  快照（t=5s）拿到 2 行，位点 pos=5
  正确做法：从 pos=6 接着重放 → 只有 1 条
  错误做法：快照之后从 pos=1 重放 → 1001 从 cancelled 退回 created

== D. 至少一次 + 下游幂等：pos=2 之后崩过一次 ==
  按主键 upsert：2 行
  追加历史表：7 行（pos=2 重复投递了一次）
```

## 生产版

镜像与版本（钉死）：

- `mysql:8.0` → 实际 `8.0.46`
- `apache/kafka:3.7.0`（KRaft 单节点，无 ZooKeeper）
- `debezium/connect:2.7.3.Final`

端口：MySQL `13316`、Kafka `19092`（外部监听）、Connect REST `18083`。

```bash
cd stack
docker compose up -d --wait
./run.sh all        # 依次跑 S1–S7
./run.sh down       # 清容器和卷
```

单场景可以单独跑：`./run.sh setup`、`./run.sh s1` … `./run.sh s7`（S2 依赖 S1 注册的连接器）。

| 场景 | 关键点 | 真实结果（本机回显） |
|---|---|---|
| S1 初始快照 | `snapshot.mode=initial` | 3 条 `op=r`，`snapshot=first/true/last`，`pos` 全是注册前的 1867 |
| S2 增量 | 同一行改 3 次 + 删 1 行 | 4 条变更 + 1 条墓碑，`pos` 2091→3153、`gtid` 12→15 |
| S3 位点续传 | stop → 写 2 行 → resume | 位点提交在 `connect_offsets`；topic 8 → 10 条，只补新事件 |
| S4 下游幂等 | 消费者回放两遍 | 两遍都 9 条事件、`orders_view` 4 行 |
| S5 DDL 演进 | `ALTER TABLE ADD COLUMN` | `shop` topic 先来一条 schema change，之后事件多 `channel` |
| S6 位点过期 | purge binlog + 旧位点 | `Error code: 1236`，新数据 11 → 11 条，只能重做全量 |
| S7 可退 | pause / resume / delete | `PAUSED/PAUSED` → `RUNNING/RUNNING` |

完整回显：`.cache/prod.out`（一次 `./run.sh all` 的原始输出，未编辑）。

### S6 的复现说明

生产里 S6 是"下游停太久，`binlog_expire_logs_seconds` 把位点所在文件删了"。为了让这个条件**稳定复现**，`run.sh` 在 purge 掉旧日志之后，把位点写回服务器上最早的那个 binlog 文件（`mysql-bin.000001`，已不存在）。机制与报错和真实场景一致（`Error code: 1236`），区别只是"位点怎么变成过期的"这一步是构造的。

### 会漂的数

- `pos` / `gtid` / `updated_at` 每次重跑都不同（binlog 位点随写入增长）。
- `binlog` 文件大小随插入的数据量变，文中引用的 `2998143 / 11279 / 737 / 197` 是一次具体运行的值。
- S4 第二遍的"新增 1"来自 1003：第一遍被删掉的行，第二遍按快照事件又插了一次，紧接着被删除事件删掉；判据是最终行数（4 = 4），不是中间计数。

# 43.2 投递语义：示例包

对应正文：[43.2 投递语义：at-most / at-least / exactly-once](../../../v2/L4-组件与技术/43-消息队列/43.2-投递语义.md)

## 目录

| 路径 | 是什么 | 用什么跑 |
|---|---|---|
| `principle/` | 原理版：进程内小 broker，真的走"追加日志 / 丢 ack 重发 / 提交前被杀"三条路径，三个开关（生产幂等 / 事务 / 消费去重）穷举八种组合 | `go run ./principle`，不需要任何外部组件 |
| `kafka/` | 生产版一：Kafka 3.7.0 的幂等生产（PID + 序列号）、事务回滚与 `read_committed`、挂起事务与 LSO、fencing、消费-处理-生产 | `go run ./kafka -mode ...`，需要 Kafka 3.7.0 |
| `mysqlconsume/` | 生产版二：至少一次 + 幂等写落到 MySQL，唯一键 vs 无唯一键 vs 先提交位点 | `go run ./mysqlconsume ...`，需要 MySQL 8.0 |
| `run-kafka.sh` | 一次跑完 Kafka 的五组实验，输出见 `raw-kafka.txt` | `./run-kafka.sh` |
| `run-mysql.sh` | 一次跑完 MySQL 的三组实验，输出见 `raw-mysql.txt` | `./run-mysql.sh` |
| `raw-principle.txt` / `raw-kafka.txt` / `raw-mysql.txt` | 原始输出，正文里的数字全部来自这三个文件 | — |

## 前置

```bash
# Kafka 3.7.0（KRaft 单节点，容器内外都用 19093）
docker run -d --name luban432-kafka -p 19093:19093 \
  -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_LISTENERS=PLAINTEXT://:19093,CONTROLLER://:19094 \
  -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:19093 \
  -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19094 \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
  apache/kafka:3.7.0

# MySQL 8.0（生产版二用，端口 13317）
docker run -d --name luban432-mysql -p 13317:3306 \
  -e MYSQL_ROOT_PASSWORD=luban432 -e MYSQL_DATABASE=luban432 mysql:8.0
```

客户端：Go 1.27.1，`github.com/twmb/franz-go v1.18.1`（原生支持事务、`read_committed`、`SendOffsetsToTransaction`），`github.com/go-sql-driver/mysql v1.11.0`。

## 跑法

```bash
go run ./principle                 # 原理版，无依赖
./run-kafka.sh  > raw-kafka.txt    # 生产版一
./run-mysql.sh  > raw-mysql.txt    # 生产版二
```

`run-kafka.sh` 每一段都建**新 topic**、用**新 transactional.id**、进**新消费组**（名字带 `$(date +%H%M%S)`）。原因有两个：同一个 `transactional.id` 反复用会抬 epoch；老消费组残留成员会让新进程等会话超时。想复现完全一样的数字，就照这个规矩来。

## 关键输出（原始文件里的几行）

```text
--- 开了幂等（默认）的日志 ---
baseOffset: 0 baseSequence: 0 producerId: 26 ... isTransactional: false
baseOffset: 1 baseSequence: 1 producerId: 26 ... isTransactional: false
--- 关掉幂等（DisableIdempotentWrite）的日志 ---
baseOffset: 0 baseSequence: 0 producerId: -1 ...
baseOffset: 1 baseSequence: 0 producerId: -1 ...
```

```text
baseOffset: 3 baseSequence: -1 producerId: 27 isTransactional: true isControl: true endTxnMarker: ABORT
isolation=committed 读到 0 条
isolation=uncommitted 读到 3 条
```

```text
读已提交：20 条（偏移 21–40）；朴素版：40 条
pay_event：行数 20，不同 event_id 20      # 唯一键吸收重放
pay_event_naive：行数 40，不同 event_id 20 # 没有唯一键，重放就是两行
位点已提交到 20，业务还没写就 exit 137 → pay_event 行数 0
```

## 哪些数字会漂

- `producerId`（26、27、15…）每次进程启动都不同，它是 broker 分配的，不是常量。
- topic 名、组名、`transactional.id` 的尾巴带时间戳，正文统一写成 `t-abort` / `tx-ctp` 之类。
- `run-kafka.sh` 第 3 段要用 20 秒挂住一个事务，整脚本约 1 分 50 秒。
- 第 5 段重放前必须等 8 秒：`kill -9` 不会发 `LeaveGroup`，旧会话超时（这里设成 6 秒）之后新进程才能拿到分区。
- 事务回滚后读已提交可能先读不到：`ABORT` 标记落盘前 LSO 不前进。脚本里 `sleep 2` 就是等这个。

# 43.5 积压与背压：示例包

对应正文：[43.5 积压与背压](../../../v2/L4-组件与技术/43-消息队列/43.5-积压与背压.md)

## 目录

| 路径 | 是什么 | 用什么跑 |
|---|---|---|
| `principle/` | 原理版：不装任何组件，用整数算术算三件事——L/P/C 决定能不能排空、分区倾斜下总 lag 与最大分区差几倍、三种缓冲策略（无界/丢弃/暂停）把多出来的货放在哪 | `go run ./principle` |
| `kafka/` | 生产版一：Kafka 3.7.0 上两条消费路径（收到即提交 vs 处理完提交 + `PauseFetchTopics` 停拉），同一输入下第 12 秒 `SIGKILL`，比“丢多少 / 重放多少” | `go run ./kafka -mode ...`，见 `run-kafka.sh` |
| `rabbitmq/` | 生产版二：RabbitMQ 3.13 上 `prefetch=0` 与 `prefetch=50` 的对照（推模式 + broker 侧流控） | `go run ./rabbitmq -mode ...`，见 `run-rabbitmq.sh` |
| `run-kafka.sh` | 一次跑完 Kafka 两组实验，输出见 `raw-kafka.txt` | `./run-kafka.sh` |
| `run-rabbitmq.sh` | 一次跑完 RabbitMQ 两组实验，容器没起会自己起，输出见 `raw-rabbitmq.txt` | `./run-rabbitmq.sh` |
| `raw-*.txt` | 原始输出，正文里的数字全部来自这三个文件 | — |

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

# RabbitMQ 3.13.7（默认用户改成 luban，否则 guest 只允许本机回环连接）
docker run -d --name luban435-rmq -p 5672:5672 \
  -e RABBITMQ_DEFAULT_USER=luban -e RABBITMQ_DEFAULT_PASS=luban \
  rabbitmq:3.13-alpine
```

客户端：Go 1.27.1 + `github.com/twmb/franz-go v1.18.1`（含 `pkg/kadm v1.13.0` 读 broker 侧 lag）+ `github.com/rabbitmq/amqp091-go v1.10.0`。

## 跑法

```bash
go run ./principle > raw-principle.txt    # 原理版，无依赖
./run-kafka.sh > raw-kafka.txt            # 生产版一（约 1.5 分钟）
./run-rabbitmq.sh > raw-rabbitmq.txt      # 生产版二（约 40 秒）
```

`run-kafka.sh` 每次建**带时间戳的新主题**和**新消费组**，避免历史位点污染；脚本最后一步用同一个组重启，数“能拿回多少条”。消费组的会话超时在代码里设成 6 秒，这样硬杀之后约 4 秒就能完成再均衡——生产默认 45 秒，正文里已注明差别。

## 关键输出（原始文件里的几行）

```text
# 原理版：三种策略，处理速度一样，差别只在多出来的货放哪
策略            缓冲峰值    丢弃      卡在生产端    处理完    结束时队首已等
无界缓冲        18000       0         0             2000      9000 ms
有界+暂停生产   300         0         17700         2000      1499 ms

# Kafka：收到即提交 → lag=0，进程里 27955 条，重启拿回 0 条
【崩溃前】broker 视角：总 lag=0，最大分区 lag=0（可读=true）
【崩溃前】进程内还没处理的记录：27955 条；已处理 2044 条
【重放结束】同一个组从已提交位点继续，实际拿到 0 条

# Kafka：处理完提交 + 停拉 → lag=13872 说真话，重启全部拿回
【崩溃前】broker 视角：总 lag=13872，最大分区 lag=4624（可读=true）
【崩溃前】在途（已拉未提交）500 条；已处理 16192 条
【重放结束】同一个组从已提交位点继续，实际拿到 13872 条

# RabbitMQ：prefetch=0 把 2.8 万条推进客户端，prefetch=50 卡在 50 条
q-bp-203929 0     28564      # prefetch=0 第 8 秒：ready/unacknowledged
q-bp-203929 28238 50         # prefetch=50 第 8 秒
```

> 会漂的数：生产耗时（约 12 秒，随机抖动 ±10%）、“已处理/在途”的每秒读数（取决于本机调度）、堆内存的瞬时值（GC 时机）。判据看形状与量级，不看最后一位。

## 两个实验的共同设计

同样的输入、同样的处理耗时、同样在第 12 秒 `SIGKILL` 自己（`syscall.Kill(os.Getpid(), syscall.SIGKILL)`，不跑 defer、不刷缓冲、不发离开组请求），只改“控制点”一个变量——Kafka 改提交点与在途上限，RabbitMQ 改 prefetch。这样“丢多少 / 重放多少”的差异才能归因到那个控制点，而不是归因到输入不同。

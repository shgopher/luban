# 43.8 产品（Kafka / RocketMQ / RabbitMQ / NATS）示例

本目录支撑 `v2/L4-组件与技术/43-消息队列/43.8-产品对比.md` 的全部实测：

| 子目录 / 文件 | 证明什么 | 原始输出 |
|---|---|---|
| `principle/` | 原理版：需求 → 模型的规则匹配 | `.cache/raw-principle.txt` |
| `run-kafka.sh` | Kafka 3.7.0：回放（两个组各读一遍 + 位点重置重读）、位点存 broker、可退 | `.cache/raw-kafka.txt` |
| `rocketmq/` | RocketMQ 5.3.1：半消息三态 + 延迟级别（Go 客户端） | `.cache/raw-rocketmq-go.txt` |
| `rocketmq/txjava/` | 回查闭环（官方 Java 客户端） | `.cache/raw-txjava.txt` |
| `rabbitmq/` | RabbitMQ 3.13：TTL+死信交换机拼延迟；消费即删不可回放 | `.cache/raw-rabbitmq.txt` |
| `nats/` | NATS 2.10：Core 不落盘（错过即丢）vs JetStream 落盘可回放 | `.cache/raw-nats.txt` |
| `bench/` | 同机同步单条对照账单（TPS / p50 / p95 / p99） | `.cache/raw-bench.txt` |

## 环境

```bash
./up.sh      # 起 kafka(19593) / rabbit(15673) / nats(4222)；RocketMQ 复用 43.7 的 rmq437-ns/rmq437-broker(9876/10911)
./down.sh    # 收尾（删容器与 topic）
```

版本：apache/kafka:3.7.0（KRaft 单节点）、apache/rocketmq:5.3.1（单节点，broker 堆 384m）、
rabbitmq:3.13-alpine、nats:2.10-alpine（-js）。本机 Apple M1 + Docker Desktop。

## 各部分跑法

```bash
go run ./principle                       # 原理版规则匹配
./run-kafka.sh                           # Kafka 回放三连
go run ./rocketmq                        # 事务消息 + 延迟级别（约 85 秒）
./rocketmq/txjava/run.sh                 # Java 客户端的回查闭环（约 45 秒）
go run ./rabbitmq                        # TTL+DLX 延迟 + 不可回放
go run ./nats                            # Core vs JetStream
go run ./bench                           # 四产品同步单条对照账单（约 1 分钟）
```

注意两点：

1. **回查必须用 Java 客户端验证**。`apache/rocketmq-client-go/v2 v2.1.2` 的事务生产者
   收不到 broker 的回查请求：把 broker 的 `transactionCheckInterval` 调成 5 秒后，
   broker 端按 5 秒一次持续回查（Go 客户端无响应的半消息最终被移入
   `TRANS_CHECK_MAX_TIME_TOPIC`），但 Go 客户端的 `CheckLocalTransaction` 一次都不会被调；
   同一 broker、同一参数，Java 客户端 `TxDemo` 能收到回查并把消息救回。
   生产上用事务消息请用官方 Java 客户端，或先验证你选的客户端版本支持回查。
2. **回查间隔是 broker 参数**。默认 `transactionCheckInterval=30000`（30 秒）、
   半消息无结论的判定阈值 `transactionTimeOut=6000`（6 秒）、最多回查
   `transactionCheckMax=15` 次，超过即放弃。演示里用
   `mqadmin updateBrokerConfig -k transactionCheckInterval -v 5000` 临时调成 5 秒，
   该配置是运行时的，broker 重启即回到默认。

## bench 的口径与限制

- 10000 条 64 字节消息，**同步单条发送**（发一条等一条确认），单客户端、单节点、无副本。
- 这是"同步单条"的量级参考（千条/秒级），**不是**厂商页面的峰值——峰值靠批量 + 压缩 +
  多客户端并发，前置条件完全不同，见正文自检 Q3。
- 机器上同时跑着其他实验容器，绝对值会受干扰；结论只取"量级与相对差距"。

# 43.3 顺序与分区：示例包

对应正文：[43.3 顺序与分区](../../../v2/L4-组件与技术/43-消息队列/43.3-顺序与分区.md)

## 目录

| 路径 | 是什么 | 用什么跑 |
|---|---|---|
| `principle/` | 原理版：不装任何组件，用 FNV-1a + Zipf 把“key 决定倾斜”“扩容改映射”“加随机后缀打散顺序”三件事算出来 | `go run ./principle` |
| `kafka/` | 生产版一：Kafka 3.7.0 上的六组实验（倾斜、扩容、映射变化率、消费并发、停写扩容、停机重投） | `go run ./kafka -mode ...`，需要 Kafka 3.7.0 |
| `rocketmq/OrderDemo.java` | 生产版二：RocketMQ 5.3.1 的顺序队列对照（选择器选队列、顺序监听器 vs 并发监听器、扩队列改落点） | 见下方 `run-rocketmq.sh` |
| `run-kafka.sh` | 一次跑完 Kafka 的六组实验，输出见 `raw-kafka.txt` | `./run-kafka.sh` |
| `rocketmq/run-rocketmq.sh` | 一次跑完 RocketMQ 的三组实验，输出见 `raw-rocketmq.txt` | `cd rocketmq && ./run-rocketmq.sh` |
| `raw-kafka.txt` / `raw-rocketmq.txt` / `raw-principle.txt` | 原始输出，正文里的数字全部来自这三个文件 | — |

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

# RocketMQ 5.3.1：namesrv + broker（brokerIP1 用容器内网地址，客户端也在同一网络里跑）
docker network create --subnet 172.29.0.0/24 rmq-net
docker run -d --name rmqnamesrv --network rmq-net -p 9876:9876 apache/rocketmq:5.3.1 sh mqnamesrv
docker run -d --name rmqbroker --network rmq-net --ip 172.29.0.11 \
  -p 10911:10911 -p 10909:10909 \
  -e JAVA_OPT_EXT="-Xms512m -Xmx512m -Xmn256m -XX:MaxDirectMemorySize=256m" \
  -v "$PWD/rocketmq/broker.conf:/tmp/broker.conf:ro" \
  apache/rocketmq:5.3.1 sh mqbroker -c /tmp/broker.conf
```

Kafka 客户端：Go 1.27.1 + `github.com/twmb/franz-go v1.18.1`（默认分区器对带 key 的消息用 murmur2，与 Java 客户端一致）。
RocketMQ 客户端：官方镜像内的 `rocketmq-client-5.3.1.jar`，Java 21 编译、容器内运行。

> RocketMQ broker 默认堆较大，本机 Docker 需要 `JAVA_OPT_EXT` 限制到 512 MB，否则会被 OOM Kill（本条是实测踩出来的）。

## 跑法

```bash
go run ./principle                 # 原理版，无依赖
./run-kafka.sh  > raw-kafka.txt    # 生产版一
cd rocketmq && ./run-rocketmq.sh > ../raw-rocketmq.txt   # 生产版二（先按上面的命令编译一次）
```

`run-kafka.sh` 每一组实验都建**带时间戳的新 topic**、用**新消费组**，避免历史位点污染；第 6 组会 `docker pause` broker 5 秒，脚本里已配对 `unpause`。

## 关键输出（原始文件里的几行）

```text
--- 每个分区的消息条数（kafka-get-offsets.sh） ---
  0: 159    1: 154    2: 1547    3: 140

key order:1001 共 4 条，分区分布 [p1:1条 p2:3条]，日志顺序前 12 个序号 [4 1 2 3]，逆序对 3
对比 200 个 key：163 个换了分区（82%），37 个留在原分区
workers=8 处理完 200 条，耗时 164ms
逆序对：221
```

```text
send seq=1 -> queueId=2 offset=0 queueCount=4
并发监听器 消费 200 条，前 12 个到达序号 [1, 19, 20, 18, ...]，逆序对 1831
顺序监听器 消费 200 条，前 12 个到达序号 [1, 2, 3, 4, ...]，逆序对 0
send seq=201 -> queueId=6 offset=0 queueCount=8
```

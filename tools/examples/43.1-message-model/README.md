# 43.1 消息模型：Kafka / RocketMQ 生产版示例

对应章节：[43.1 消息模型：点对点 / 发布订阅](../../../v2/L4-组件与技术/43-消息队列/43.1-消息模型.md)

两个真实 broker 上的最小对照实验，回答三个问题：

1. 同一个消费组里两个消费者，消息会不会被重复投递？（点对点）
2. 两个消费组、RocketMQ 广播消费，投递次数怎么放大？（发布订阅）
3. 位点不提交 / 中途加入消费者，重复从哪来？

## 环境

| 组件 | 版本 | 说明 |
|---|---|---|
| OS | macOS 15（arm64） | 全程 loopback，没有跨机网络 |
| Go | go1.27.1 | 两个示例都是 Go |
| Kafka | 4.3.2（Scala 2.13，KRaft 单节点） | `127.0.0.1:9092` / controller `9093` |
| Kafka 客户端 | `github.com/segmentio/kafka-go` v0.4.49 | |
| RocketMQ | 5.4.0（单机 nameserver + broker） | `9876` / `10911` |
| RocketMQ 客户端 | `github.com/apache/rocketmq-client-go/v2` v2.1.2 | |
| JDK | JBR 21.0.11 | RocketMQ 用 |

Kafka 与 RocketMQ 的二进制不进仓库，放在 `../../../.cache/43.1/`（已被 `.gitignore` 忽略）。

## 一、启动 Kafka（KRaft 单节点）

```bash
cd ../../../.cache/43.1
curl -sSL -O https://archive.apache.org/dist/kafka/4.3.2/kafka_2.13-4.3.2.tgz
tar xzf kafka_2.13-4.3.2.tgz

cd kafka_2.13-4.3.2
cp config/server.properties /tmp/kraft-43.properties
sed -i '' "s#^log.dirs=.*#log.dirs=$PWD/../kafka-data#" /tmp/kraft-43.properties

ID=$(bin/kafka-storage.sh random-uuid)
bin/kafka-storage.sh format --standalone -t "$ID" -c /tmp/kraft-43.properties
KAFKA_HEAP_OPTS="-Xmx1536m -Xms1536m" bin/kafka-server-start.sh /tmp/kraft-43.properties
```

> 首次启动要加载 69 个日志段，本机花了约 80 秒；加载完成前客户端会一直报 `Connection to node -1 could not be established`。等 `kafka-topics.sh --list` 能返回，再跑实验。
>
> 机器磁盘使用率 94%，Kafka 不受影响（它没有 RocketMQ 那种按磁盘比例拒写的默认值）。

## 二、启动 RocketMQ（单机）

```bash
cd ../../../.cache/43.1
curl -sSL -O https://archive.apache.org/dist/rocketmq/5.4.0/rocketmq-all-5.4.0-bin-release.zip
unzip -q rocketmq-all-5.4.0-bin-release.zip
cd rocketmq-all-5.4.0-bin-release

# macOS 上 runserver.sh / runbroker.sh 会尝试创建 /Volumes/RAMDisk 放 GC 日志，
# 这里没有权限，直接指向本地目录（生产 Linux 不需要这一步）
sed -i '' 's#GC_LOG_DIR="/Volumes/RAMDisk"#'"$PWD"'/../rmq-gc#' bin/runserver.sh bin/runbroker.sh
mkdir -p ../rmq-gc

export ROCKETMQ_HOME=$PWD
export JAVA_HOME=$(/usr/libexec/java_home -v 21)
export JAVA_OPT_EXT="-Xms1g -Xmx1g"
bin/mqnamesrv &        # 9876
bin/mqbroker -c ../rmq-broker.conf &   # 10911
```

`rmq-broker.conf` 的关键项（单机验证用，生产别这么配）：

```
brokerClusterName=DefaultCluster
brokerName=broker-a
brokerId=0
brokerIP1=127.0.0.1
namesrvAddr=127.0.0.1:9876
autoCreateTopicEnable=true
```

> 本机磁盘使用率 94%，RocketMQ 默认 `diskMaxUsedSpaceRatio=75`，直接把生产打成
> `CODE: 14, DESC: service not available now ... the broker's disk is full [CL: 0.94 ...]`。
> 磁盘还有十几 GB，但比例超阈值就拒写。把阈值调大能撑一会；**上限是 95**（源码
> `getDiskMaxUsedSpaceRatio()` 把超过 95 的值夹回 95），磁盘真满到 99% 时调参救不了。
> 这一条和消息模型无关，但会伪装成代码问题。
>
> 本目录记录的三段输出不是同一次跑出来的：produce 与集群消费在磁盘 94% 时采集；
> 之后磁盘涨到 99%，新写入被拒，广播消费是让两个消费者去读**已存在的 20 条消息**得到的。
> 这也解释了为什么集群消费那组是 20 + 10（先启动者已读完全部，后加入者补读），
> 而不是理想的 10 + 10。

## 三、跑实验

```bash
# Kafka：点对点 / 发布订阅 / 不提交位点的重复 / min.insync.replicas 的边界 / LAG
./run-kafka.sh > raw-kafka.txt 2>&1

# RocketMQ：集群消费 / 广播消费
./run-rocketmq.sh > raw-rocketmq.txt 2>&1
```

脚本每次都建新 topic + 新消费组（名字带 `HHMMSS`），避免旧位点干扰；`run-kafka.sh` 在
`kafka-topics.sh --create` 后 sleep 2 秒，等 KRaft 把 leader 元数据同步到客户端，否则会
偶发 `Not Leader For Partition`。

## 四、原始输出

- `raw-kafka.txt`：五段实验的完整输出（含消费组位点、LAG、`--state`）。
- `raw-rocketmq.txt`：集群消费与广播消费的完整输出（含 `mqadmin consumerProgress`）。

## 五、代码结构

```
kafka/main.go
  -mode produce   写 30 条带 key 的消息（Hash 分区，同一订单固定分区）
  -mode p2p       同组两个消费者，统计各自条数与分区
  -mode pubsub    两个消费组各一个消费者，统计各自条数
  -mode dup       处理 10 条、不提交位点、退出（跑两次对比位置）
  -mode isr       把 min.insync.replicas 改成 2，acks=all 写一条，再改回 1

rocketmq/main.go
  -mode produce   写 20 条，打印每条落在哪个队列、偏移多少
  -mode cluster   同组两个集群消费者，等 rebalance 后再生产，统计队列分配
  -mode broadcast 同组两个广播消费者，统计各自收到的条数
```

## 六、哪些数字会漂

- Kafka 两个消费者的条数（本机一次 12 / 18）：分区数固定，但 key 的哈希分布与消费者拿到哪
  三个分区有关，**15 / 15 才是巧合**。脚本不校验具体条数，只校验「合计 = 30、跨消费者重复 = 0」。
- 消费耗时（3–5 秒）：首次建组有 `group.initial.rebalance.delay.ms=3000`，第二次更快。
- RocketMQ 队列分配（`consumer-1 [0 1]` / `consumer-2 [2 3]`）：默认 20 秒一轮 rebalance，
  脚本等 26 秒再生产，分配结果仍可能互换（[0 1] 给 2 号）。
- `consumerProgress` 的位点数值随消息条数变化；广播组永远查不到 broker 侧位点，这是预期。

## 七、证明不了什么

- 单副本：`acks=all` 的多数派语义需要 3 broker + RF=3，这里 RF=1，broker 会把实际 min ISR
  压到副本数（见 Kafka 源码 `Partition.effectiveMinIsr`），生产照样成功。
- loopback：没有跨 AZ 流量、TLS、丢包重传，成本与延迟都比生产乐观。
- 重平衡重复只覆盖「不提交位点」和「中途加入消费者」两种，`max.poll.interval.ms` 超时、
  GC 停顿、网络分区没有复现（真实案例见 KAFKA-14419）。

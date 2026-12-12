# 43.0-kafka-basics：这一节所有命令的可跑环境

[43.0 Kafka 上手：topic、生产消费与消费组](../../../v2/L4-组件与技术/43-消息队列/43.0-Kafka上手.md) 的两层演示。

## 环境（2026-12-12 实测）

- 服务器：Ubuntu 24.04.1 LTS，x86_64，1 核 / 1.9G 内存（小内存机器，堆压到 512m 实测可跑）
- Docker 29.10.2，镜像 `apache/kafka:4.3.2`（钉死版本，KRaft 单节点，不需要 ZooKeeper）
- 原理版：Go 1.22.2 + `github.com/twmb/franz-go v1.18.0`
- 容器内脚本路径是 `/opt/kafka/bin/`，**不在 PATH 里**，`docker exec kafka kafka-topics` 会报 `executable file not found`

## 目录

| 文件 | 是什么 |
|---|---|
| `setup.sh` | 一键起环境：拉镜像、起 KRaft 单节点容器、等就绪 |
| `teardown.sh` | 退场：删演示 topic、停并删容器、确认端口释放 |
| `src/main.go` | 原理版：约 50 行 Go（franz-go 直连 broker），演示 offset 提交与续读 |
| `src/go.mod` / `src/go.sum` | 原理版的依赖清单（版本已钉死） |
| `principle-raw.txt` | 原理版真实输出（两轮读，offset 0–2 → 3–5） |
| `raw.txt` | 生产版全部真实回显（含 4 条失败路径与再均衡现场） |

## 原理版怎么跑（先有 broker）

```bash
../setup.sh                     # 起 Kafka 容器（KRaft 单节点，9092）
docker exec kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 \
  --create --topic demo-offset --partitions 1 --replication-factor 1
printf 'msg-0\nmsg-1\nmsg-2\nmsg-3\nmsg-4\nmsg-5\n' | \
  docker exec -i kafka /opt/kafka/bin/kafka-console-producer.sh \
  --bootstrap-server localhost:9092 --topic demo-offset
cd src && go run main.go        # 两轮读：offset 0–2 提交 → 从 3 续读
```

输出见 `principle-raw.txt`；换消费组名重跑，两轮会重新从头开始——位点跟着组走，不跟机器走。

## 生产版怎么跑

```bash
./setup.sh                      # 装 + 起
# 连 / 验：raw.txt [B]–[M] 逐条照抄（topic、生产消费、消费组、lag、再均衡）
./teardown.sh                   # 退
```

## 笔记（踩过的，别再踩）

- **4.3.2 的 console producer 解析 key 的新参数是 `--reader-property parse.key=true`**；旧写法 `--property parse.key=true` 只给一行弃用警告、**key 被静默忽略**，全部消息落进同一个分区（`raw.txt` [L]）。消费端打印分区号的对应新参数是 `--formatter-property print.partition=true`。
- 没指定 key 时分区器是 sticky 的：一批消息会**粘在同一个分区**里（[G] 里 3 条全在分区 2，再生产的 2 条全在分区 0），不是轮询均分。
- 消费者先起先占分区：第一个进组的成员可能独占全部分区。要观察「两个成员各分 1 个分区」，先让两个成员都在组里再生产（[M] 用轮询 members 等齐再生产）。
- 消费组命令在消费者活跃时可能报 `Timed out waiting for a node assignment (FIND_COORDINATOR)`——小内存机器上多个 JVM 同时启动把 1 核 CPU 打满导致，等几秒重试即可。
- `kafka-consumer-groups --describe` 对没有成员的组会打印 `has no active members`，位点数据仍完整；位点存在系统 topic `__consumer_offsets` 里（`--list` 里那个唯一剩下的名字），它由 broker 自动创建，别删。
- 删除 topic 是异步的：broker 空闲时瞬间完成，忙时 `--list` 可能还能看到它一会儿；删不存在的 topic 报 `Topic 'xx' does not exist as expected`。
- 连错端口不会立刻报错：AdminClient 先 WARN `Connection ... could not be established` 约 60 次（60 秒），最后报 `TimeoutException: Timed out waiting for a node assignment`——看到 WARN 就该去查端口，别等它超时。

# 43.10 复制与高可用：写几个副本才回 ack

对应正文：[43.10 复制与高可用](../../../v2/L4-组件与技术/43-消息队列/43.10-复制与高可用.md)

这套例子干三件事：

1. `sim/`：三副本宕机推演，纯算术，不需要任何中间件，`go run .` 直接出表；
2. `kafka/`：真起 3 控制器 + 3 broker 的 Kafka 3.7.0（KRaft），把"停 1 台 / 停 2 台 / `acks=1` / 脏选举 / 对照"六步跑一遍，留真实回显；
3. `rocketmq/`：DLedger（Raft）三节点的配置与启动方式。**这条没跑通**，失败输出原样留在下面，别当成已验证。

## 目录

```
sim/        main.go           三副本推演（无依赖）
kafka/      docker-compose.yml 3 controller + 3 broker
            run.sh            六步实验，输出全部落 .cache/run.log
            client/main.go    写入/清点工具（franz-go）
rocketmq/   docker-compose.yml 1 nameserver + 3 broker 的 DLedger 组
            conf/n{0,1,2}/     每个节点一份 broker.conf（只改 dLegerSelfId 与端口）
            local/             单容器三端口布局（同样未跑通）
```

## 前置

- Docker Desktop，建议 ≥ 8 GB 内存。本机 4 GB 时 6 个 Kafka 容器 + 后续的 RocketMQ 容器会把
  daemon 压到 `500 Internal Server Error`（重启 Docker Desktop 才恢复），这是环境限制，不是实验本身的问题。
- Go 1.25+（`sim/` 与 `kafka/client/` 各自是独立 module）。

## 一、推演：不需要集群

```bash
cd sim && go run .
```

真实输出（macOS 15.6 / Apple M1 / go1.27.1）：

```text
== 场景 A：两个从站只落后 3 条，都还在同步窗口内 ==
配置                      ISR  这次写  已 ack 新主位点  丢失  还能写  结论
acks=1                    3    成功    500    497       3     能
acks=all + min.insync=2   3    成功    497    497       0     能
acks=all + min.insync=3   3    成功    497    497       0     不能
acks=1 + 允许脏选举       3    成功    500    497       3     能

== 场景 B：两个从站落后 50 条，都已被踢出同步副本 ==
配置                      ISR  这次写  已 ack 新主位点  丢失  还能写  结论
acks=1                    1    成功    500    —         0     不能    没有可当主的副本：分区离线
acks=all + min.insync=2   1    拒绝    —      —         0     不能    拒绝写入：ISR 少于 min.insync.replicas
acks=all + min.insync=3   1    拒绝    —      —         0     不能    拒绝写入：ISR 少于 min.insync.replicas
acks=1 + 允许脏选举       1    成功    500    450       50    能      脏选举：落后的副本当了主
```

模型的边界：把"落后多久"简化成"落后几条"（真实 Kafka 用 `replica.lag.time.max.ms` 计时）；
没有模拟高水位推进、日志截断、消费者位点。所以这张表回答的是"丢几条"，不是"读得到几条"——
后者由 `kafka/` 那套实验回答。

## 二、真集群：六步实验

```bash
cd kafka
docker compose up -d                 # 6 个容器，约 20 秒后可用
bash run.sh                          # 全程约 4 分钟，输出同时写进 .cache/run.log
```

`run.sh` 依次做：建主题（1 分区 3 副本 `min.insync=2`）→ 停 1 台（当时是主）→ 停第 2 台 →
`acks=all` 被拒 → 同状态下 `acks=1` 写 200 条 → kill 掉唯一活着的 broker → 开脏选举 → 对照组装新集群。

真实回显（节选，完整版见 `.cache/run.log`）：

```text
########## 1. 建主题 ##########
  Partition: 0  Leader: 13  Replicas: 13,11,12  Isr: 13,11,12
acks=all 写入 10 条：成功 10，失败 0，耗时 173ms

########## 2. 停 1 台（正好是主）##########
  Partition: 0  Leader: 11  Replicas: 13,11,12  Isr: 11,12
acks=all 写入 10 条：成功 10，失败 0，耗时 103ms
读到：从最早位置读到 20 条

########## 3. 停第 2 台 ##########
  Partition: 0  Leader: 12  Replicas: 13,11,12  Isr: 12
acks=all 写入 1 条：成功 0，失败 1，耗时 5.264s
broker 侧记录：NotEnoughReplicasException: The size of the current ISR Set(12)
  is insufficient to satisfy the min.isr requirement of 2 for partition orders-0

########## 4. 同状态换 acks=1 ##########
acks=1 写入 200 条：成功 200，失败 0，耗时 460ms
客户端可见的位置（高水位）：orders:0:20

########## 5. kill 唯一活着的 broker ##########
acks=all 写入 1 条：成功 0，失败 1，耗时 5.002s（写不进去，分区没有主）

########## 6. 脏选举 ##########
  Partition: 0  Leader: none  Replicas: 13,11,12  Isr: 12
Completed updating config for topic orders.
Successfully completed leader election (UNCLEAN) for partitions orders-0
  Partition: 0  Leader: 11  Replicas: 13,11,12  Isr: 11
已 ack 220，宕机后还能读到的：20 条 → 丢 200

########## 7. 对照：acks=all + kill 主 ##########
acks=all 写入 300 条：成功 300，失败 0，耗时 15.318s
  Partition: 0  Leader: 12  Replicas: 11,12,13  Isr: 12,13
读到：从最早位置读到 300 条（丢 0）
```

### 高水位探针（正文里"210 条 / 10 条"的来源）

停掉两个从站、只剩主时，用 `acks=1` 写 200 条，然后分别看"磁盘上"和"消费者可见"：

```bash
# 客户端可见位置（高水位）
docker exec k43-1 /opt/kafka/bin/kafka-get-offsets.sh --bootstrap-server k43-1:9094 --topic t2
# 磁盘上真实条数（直接读日志段，绕过高水位）
docker exec k43-1 /opt/kafka/bin/kafka-dump-log.sh \
  --files /var/lib/kafka/data/t2-0/00000000000000000000.log --print-data-log | grep -c "pay-"
```

真实回显：`t2:0:10` 与 `210`。把两个从站 `docker start` 回来后，`kafka-get-offsets` 变成
`t2:0:210`，`client` 的 consume 也读到 210 条——高水位是靠从站拉取推进的，没有从站，它就不动。

## 三、RocketMQ DLedger：没跑通，原样记录

配置就在 `rocketmq/conf/n{0,1,2}/broker.conf`（三节点同主机名互指）和 `rocketmq/local/n{0,1,2}.conf`
（单容器三端口）。两种布局都在 `DLedgerConfig.initSelfAddress` 处失败：

```text
# 三容器布局
ERROR main - BrokerController#initialize: unexpected error occurs
java.lang.IllegalArgumentException: [DLedgerConfig] fail to init self address, config: ...

# 单容器三端口布局（1 nameserver + 3 broker 进程）
ERROR main - BrokerController#initialize: unexpected error occurs
java.lang.StringIndexOutOfBoundsException: String index out of range: -1
  at io.openmessaging.storage.dledger.DLedgerConfig.initSelfAddress(DLedgerConfig.java:437)
```

排查过、排除过的：镜像默认用户 `rocketmq(3000)` 写不了 root 建的命名卷（改成 `user: "0"` 后
日志才落盘）、日志目录在 `/root/logs` 而不是 `/home/rocketmq/logs`、`namesrvAddr` 与
`brokerIP1` 的解析。**没有排除**：`dLegerPeers` 的解析本身就失败，说明问题在"我写的 peers
格式 / 端口布局"这一层，而不是网络。

要接着跑通，缺的是：一个能让 `initSelfAddress` 认下来的 peers 布局。按官方文档最稳的做法是
三台能互相解析主机名的机器，`dLegerPeers=n0:host1:40911;n1:host2:40911;n2:host3:40911`，
三个节点只改 `dLegerSelfId`，然后验三件事：写一条后两个节点都有；杀掉主，10 秒内选出新主且能写；
停 2 台写入失败。这三步没有完成，正文里 DLedger 的"多数派提交 / 自动切主"就只算文档语义。

## 会漂的数

- `Isr` 缩容要等 `replica.lag.time.max.ms`（本实验 6 秒）+ 控制器一轮检查，8 秒是个下限，机器慢时会更久。
- 每次重建集群，`Leader` 落在哪个 broker 上不确定（13/11/12 都见过），所以"停 1 台正好停的是主"这一步不是每次都踩中；没踩中时它演示的是"停从站"。
- `acks=all` 写 300 条耗时 7–15 秒，取决于单机 IO 与 JVM 冷热，绝对值不必对齐。
- 脏选举的失败率与"已 ack / 可读"的具体数字，取决于你在哪一刻 kill：本实验刻意把从站停掉、让 ISR 只剩主，才得到"220 → 20"这个确定结果。

# 62.5 Flink / Kafka Streams 示例区

对应书稿：[62.5 Flink / Kafka Streams](../../../v2/L4-组件与技术/62-实时计算与流处理/62.5-Flink与KafkaStreams.md)

验证环境与版本见 [raw/run-env.txt](raw/run-env.txt)。所有命令都在本目录（`tools/examples/62.5-flink-kafka-streams/`）下执行。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/main.go` | 原理版：Go 标准库模拟 Flink key group 与 Kafka 分区两种分配，103 行 |
| `app/GmvStreamsApp.java` | 生产版 B：Kafka Streams 3.7.0 窗口聚合，输出到 `gmv-streams` |
| `app/OrderProducer.java` | 给 Kafka Streams 造数据：12 条订单 + 3 条关窗记录（模式 `all` / `no-tick` / `close-only`） |
| `sql/job.sql` | 生产版 A：Flink SQL 1.20.6 完整 DDL + INSERT |
| `sql/fail-1-kafka-pk.sql` | 失败路径 1：`'connector'='kafka'` + `PRIMARY KEY` |
| `sql/fail-2-key-fields.sql` | 失败路径 2：`upsert-kafka` 里写了 `key.fields` |
| `data/orders.jsonl` | 40 条原始订单（不带 key） |
| `data/orders-keyed.txt` | 每行 `order_id\|json`，44 行（40 条订单 + 4 条哨兵 s1–s4） |
| `raw/` | 每条命令的真实原始输出 |

## 一、原理版（只依赖 Go）

```bash
docker run --rm -v "$PWD/principle:/app" -w /app golang:1.27.1-bookworm \
  sh -c "go version && go run main.go"
```

输出见 `raw/principle-output.txt`：Flink 并行度 2 负载 932/68、4 为 798/134/34/34；Kafka 并行度 2 负载 231/769；2→4 共 7/10 个 key 换任务（K3,K4,K5,K6,K7,K8,K10），K1（601 条）始终是单 task 热点。

## 二、生产版：起 Kafka

```bash
docker network create luban625-net

docker run -d --name luban625-kafka --network luban625-net --network-alias luban625-kafka \
  --memory 768m -p 127.0.0.1:19092:9092 \
  -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
  -e KAFKA_LISTENERS=PLAINTEXT://:9092,CONTROLLER://:9093 \
  -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://luban625-kafka:9092 \
  -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
  -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
  -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@localhost:9093 \
  -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
  -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
  -e KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS=0 \
  -e KAFKA_HEAP_OPTS="-Xms128m -Xmx256m" \
  apache/kafka:3.7.0

docker logs luban625-kafka 2>&1 | grep "Kafka Server started"
```

建 topic、灌订单：

```bash
K="docker exec luban625-kafka /opt/kafka/bin"
$K/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic orders \
  --partitions 2 --replication-factor 1 --config retention.ms=-1
$K/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic orders-streams \
  --partitions 2 --replication-factor 1 --config retention.ms=-1
$K/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic gmv \
  --partitions 1 --replication-factor 1 --config cleanup.policy=compact
$K/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic gmv-streams \
  --partitions 1 --replication-factor 1
$K/kafka-console-producer.sh --bootstrap-server localhost:9092 --topic orders \
  --property parse.key=true --property key.separator='|' < data/orders-keyed.txt
$K/kafka-get-offsets.sh --bootstrap-server localhost:9092 --topic orders   # 22 / 22
```

`retention.ms=-1` 不能省：默认保留 7 天，按记录时间戳判定；用旧日期造的数据会在几分钟内被删段（见 `raw/fail-5-retention.txt`）。

## 三、生产版 A：Flink SQL 1.20.6

```bash
mkdir -p jars && curl -fSL -o jars/flink-sql-connector-kafka-3.4.0-1.20.jar \
  https://repo1.maven.org/maven2/org/apache/flink/flink-sql-connector-kafka/3.4.0-1.20/flink-sql-connector-kafka-3.4.0-1.20.jar

docker run -d --name luban625-flink --network luban625-net --memory 1280m \
  -v "$PWD":/work \
  -v "$PWD/jars/flink-sql-connector-kafka-3.4.0-1.20.jar":/opt/flink/lib/flink-sql-connector-kafka-3.4.0-1.20.jar:ro \
  --entrypoint sleep flink:1.20.6-scala_2.12-java11 infinity

# 跑作业（命令会一直挂着；停：docker exec luban625-flink pkill -f SqlClient）
docker exec -e JVM_ARGS=-Xmx768m luban625-flink \
  /opt/flink/bin/sql-client.sh embedded -Dexecution.target=local -f /work/sql/job.sql

# 约 30 秒后读结果
docker exec luban625-kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic gmv --from-beginning --timeout-ms 5000
```

输出 6 行，见 `raw/flink-sql-6rows.txt`（117、133、140、237、273、280，顺序不保证）。

失败路径与回滚：

```bash
# 失败路径 1：kafka connector + PRIMARY KEY（INSERT 时抛 ValidationException）
docker exec -e JVM_ARGS=-Xmx512m luban625-flink \
  /opt/flink/bin/sql-client.sh embedded -Dexecution.target=local -f /work/sql/fail-1-kafka-pk.sql
# 失败路径 2：upsert-kafka + key.fields（INSERT 时抛 Unsupported options）
docker exec -e JVM_ARGS=-Xmx512m luban625-flink \
  /opt/flink/bin/sql-client.sh embedded -Dexecution.target=local -f /work/sql/fail-2-key-fields.sql

# 回滚/重跑：停作业 -> 删并重建 gmv -> 再跑 job.sql
docker exec luban625-flink pkill -f org.apache.flink.table.client.SqlClient
docker exec luban625-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --delete --topic gmv
sleep 3
docker exec luban625-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic gmv \
  --partitions 1 --replication-factor 1 --config cleanup.policy=compact
```

重跑后再消费仍是同样的 6 行（`raw/flink-rerun-after-delete.txt`）。

## 四、生产版 B：Kafka Streams 3.7.0

```bash
# 依赖：apache/kafka 镜像的 /opt/kafka/libs 已带齐 kafka-streams、kafka-clients、rocksdbjni、jackson、slf4j
docker cp luban625-kafka:/opt/kafka/libs /tmp/luban625-kafka-libs
docker run --rm -v "$PWD/app":/app -v /tmp/luban625-kafka-libs:/libs -w /app \
  --memory 512m eclipse-temurin:21-jdk \
  sh -c "javac -cp '/libs/*' -d out GmvStreamsApp.java OrderProducer.java"

# 起应用
docker run -d --name luban625-streams --network luban625-net --memory 640m \
  -v "$PWD/app":/app --entrypoint sh apache/kafka:3.7.0 -c \
  "mkdir -p /tmp/kafka-logs && exec java -Dkafka.logs.dir=/tmp/kafka-logs \
   -Dlog4j.configuration=file:/opt/kafka/config/log4j.properties \
   -cp '/app/out:/opt/kafka/libs/*' GmvStreamsApp luban625-kafka:9092"
# 等日志出现 State transition from REBALANCING to RUNNING

# 只发 12 条订单，不发关窗记录 -> 20 秒后 gmv-streams 是空的
docker run --rm --network luban625-net --memory 384m -v "$PWD/app":/app \
  --entrypoint java apache/kafka:3.7.0 -cp "/app/out:/opt/kafka/libs/*" \
  OrderProducer luban625-kafka:9092 no-tick
# 再发 3 条关窗记录 -> 输出 north 58 / south 62 / west 66
docker run --rm --network luban625-net --memory 384m -v "$PWD/app":/app \
  --entrypoint java apache/kafka:3.7.0 -cp "/app/out:/opt/kafka/libs/*" \
  OrderProducer luban625-kafka:9092 close-only

# 读结果
docker exec luban625-kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic gmv-streams --from-beginning --property print.key=true --timeout-ms 5000
# 看状态与位点
docker exec luban625-kafka /opt/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server localhost:9092 --describe --group gmv-streams-app
docker exec luban625-kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server localhost:9092 --describe --topic gmv-streams-app-gmv-store-changelog
```

失败路径（均在 `raw/` 有原始输出）：

- `fail-3-missing-deps.txt`：classpath 只放 `kafka-streams-3.7.0.jar` + `kafka-clients-3.7.0.jar` -> `NoClassDefFoundError: org/rocksdb/RocksDBException`。
- `fail-4-missing-value-serde.txt`：把 `Materialized...withKeySerde/withValueSerde` 去掉 -> `ConfigException: Please specify a value serde ...`。
- `fail-5-retention.txt`：旧日期数据 + 默认保留期 -> Kafka 删段日志。

回滚/重放：

```bash
docker rm -f luban625-streams
docker exec luban625-kafka /opt/kafka/bin/kafka-streams-application-reset.sh \
  --bootstrap-server localhost:9092 --application-id gmv-streams-app \
  --input-topics orders-streams --force
docker exec luban625-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --delete --topic gmv-streams
sleep 3
docker exec luban625-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic gmv-streams \
  --partitions 1 --replication-factor 1
# 再按上面「起应用」命令重启 luban625-streams，然后读 gmv-streams：north 58 / south 62 / west 66
```

只删消费组不换 state dir 时，Kafka Streams 从 latest 读，重放没有输出；必须用 reset 工具把输入 offset 重置到 0。

## 五、清理

```bash
docker rm -f luban625-kafka luban625-streams luban625-flink
docker network rm luban625-net
rm -rf /tmp/luban625-kafka-libs app/out jars
```

## raw 文件对照

| 文件 | 对应命令 / 现象 |
|---|---|
| `principle-output.txt` | `go run main.go` |
| `flink-sql-6rows.txt` | `job.sql` 跑完读 `gmv` |
| `flink-rerun-after-delete.txt` | 删并重建 `gmv` 后重跑 `job.sql` |
| `fail-1-kafka-pk.txt` | `fail-1-kafka-pk.sql` 的报错 |
| `fail-2-key-fields.txt` | `fail-2-key-fields.sql` 的报错 |
| `fail-3-missing-deps.txt` | 只带两个 jar 启动 GmvStreamsApp |
| `fail-4-missing-value-serde.txt` | 去掉 serde 启动 GmvStreamsApp |
| `fail-5-retention.txt` | Kafka broker 的 retention 删段日志 |
| `streams-produce-no-tick.txt` / `streams-before-close.txt` | 12 条订单后的产出（0 行） |
| `streams-produce-close.txt` / `streams-output.txt` | 3 条关窗记录后的产出（north 58 / south 62 / west 66） |
| `streams-consumer-group.txt` | 消费组位点（orders-streams 5 / 10） |
| `streams-log-config.txt` | 应用日志里的配置与事务证据 |
| `streams-internal-topics.txt` | `gmv-streams-app-gmv-store-changelog` 描述 |
| `streams-reset-tool.txt` / `streams-reset-replay.txt` | reset 工具输出 / 重放结果 |
| `run-env.txt` | 验证环境与版本 |
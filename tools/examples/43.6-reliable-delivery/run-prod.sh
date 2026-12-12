#!/usr/bin/env bash
# 43.6 可靠投递与幂等消费：生产版复跑脚本（Kafka 3.7.0 + Redis 7 + MySQL 8.0）。
#
# 前置：
#   1) Kafka 3.7.0（KRaft 单节点）在 127.0.0.1:19096：
#      docker run -d --name luban436-kafka -p 19096:19096 \
#        -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
#        -e KAFKA_LISTENERS=PLAINTEXT://:19096,CONTROLLER://:19097 \
#        -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:19096 \
#        -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
#        -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
#        -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19097 \
#        -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
#        -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
#        -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
#        apache/kafka:3.7.0
#   2) MySQL 8.0 在 127.0.0.1:13317（root/luban432，库 luban432）：
#      docker run -d --name luban432-mysql -p 13317:3306 \
#        -e MYSQL_ROOT_PASSWORD=luban432 -e MYSQL_DATABASE=luban432 mysql:8.0
#   3) Redis 7 在 127.0.0.1:16379：
#      docker run -d --name luban436-redis -p 16379:6379 redis:7-alpine
#
# 每轮都建新 topic / 新消费组、清表，避免历史位点与数据互相污染。
set -uo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod
S=$(date +%H%M%S)
BS=127.0.0.1:19096
KC=luban436-kafka
MC=luban432-mysql

K() { docker exec "$KC" "/opt/kafka/bin/$1" --bootstrap-server $BS "${@:2}"; }
M() { docker exec -i "$MC" mysql -uroot -pluban432 luban432 -N -e "$1" 2>/dev/null; }
newtopic() { K kafka-topics.sh --create --topic "$1" --partitions 1 >/dev/null 2>&1; sleep 1; }
lag() { K kafka-consumer-groups.sh --describe --group "$1" 2>/dev/null | awk -v g="$1" '$1==g {print "    partition "$2"  CURRENT-OFFSET="$4"  LOG-END-OFFSET="$5"  LAG="$6}'; }
rows() { M "SELECT CONCAT('    $1 = ', COUNT(*), ' 行 / ', COUNT(DISTINCT event_id), ' 个不同 event_id') FROM $1;"; }

mkdir -p .cache
go build -o .cache/mq ./mq || exit 1
MQ=.cache/mq

echo "== 环境 =="
docker exec "$KC" sh -c 'echo -n "Kafka: "; ls /opt/kafka/libs | grep -oE "^kafka_[0-9.]+-[0-9.]+" | head -1'
echo -n "Redis: "; redis-cli -p 16379 info server | grep -oE "redis_version:.*"
echo -n "MySQL: "; M "SELECT VERSION();"
grep -E "franz-go|go-redis|go-sql-driver" go.mod | sed 's/^/  /'

echo
echo "== 建表：一张带唯一键，一张不带（对照）=="
M "DROP TABLE IF EXISTS payment_effect; CREATE TABLE payment_effect(event_id VARCHAR(40) PRIMARY KEY, amount INT NOT NULL, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP);
   DROP TABLE IF EXISTS payment_effect_naive; CREATE TABLE payment_effect_naive(id BIGINT AUTO_INCREMENT PRIMARY KEY, event_id VARCHAR(40) NOT NULL, amount INT NOT NULL, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP);"
M "SHOW CREATE TABLE payment_effect\G" | grep -E "PRIMARY KEY" | sed 's/^/    /'
M "SHOW CREATE TABLE payment_effect_naive\G" | grep -E "PRIMARY KEY" | sed 's/^/    /'

# ---------------------------------------------------------------- 实验 1
echo
echo "== 1. 没有去重表：20 条、每 5 条提交一次、处理到第 12 条时 kill -9 =="
T1="t-nodedupe-$S"; G1="g-nodedupe-$S"; newtopic "$T1"
M "TRUNCATE payment_effect_naive;"
$MQ -mode produce -topic "$T1" -n 20 -v=false
echo "--- 崩溃前 ---"
$MQ -mode consume -topic "$T1" -group "$G1" -dedup none -commit-every 5 -crash-at 12 -v=false || true
echo "--- 崩溃瞬间 broker 上的位点与 lag（位点停在 10，10 条待投）---"; lag "$G1"
sleep 6   # 等旧成员的会话被踢出，新进程才能拿到分区
echo "--- 重启后（从位点 10 继续，11..20 重新投递）---"
$MQ -mode consume -topic "$T1" -group "$G1" -dedup none -commit-every 5 -idle 5s
rows payment_effect_naive

# ---------------------------------------------------------------- 实验 2
echo
echo "== 2. 同一份输入，去重表换成 Redis SET NX EX =="
T2="t-redis-$S"; G2="g-redis-$S"; newtopic "$T2"
M "TRUNCATE payment_effect_naive;"
redis-cli -p 16379 flushdb >/dev/null
$MQ -mode produce -topic "$T2" -n 20 -v=false
$MQ -mode consume -topic "$T2" -group "$G2" -dedup redis -commit-every 5 -crash-at 12 || true
sleep 6
$MQ -mode consume -topic "$T2" -group "$G2" -dedup redis -commit-every 5 -idle 5s
rows payment_effect_naive
echo -n "    Redis 里留下的去重键数量: "; redis-cli -p 16379 --scan --pattern "dedupe:evt-*" | wc -l | tr -d ' '
echo -n "    抽查一个键的 TTL（秒）: "; redis-cli -p 16379 ttl "dedupe:evt-0001"

# ---------------------------------------------------------------- 实验 3
echo
echo "== 3. 去重键改由消费者自己生成（每次重投都是新键）=="
T3="t-selfkey-$S"; G3="g-selfkey-$S"; newtopic "$T3"
M "TRUNCATE payment_effect_naive;"
redis-cli -p 16379 flushdb >/dev/null
$MQ -mode produce -topic "$T3" -n 20 -v=false
$MQ -mode consume -topic "$T3" -group "$G3" -dedup redis -keygen consumer -commit-every 5 -crash-at 12 || true
sleep 6
$MQ -mode consume -topic "$T3" -group "$G3" -dedup redis -keygen consumer -commit-every 5 -idle 5s
rows payment_effect_naive

# ---------------------------------------------------------------- 实验 4
echo
echo "== 4. 去重位交给 MySQL 的唯一键（不再单独维护键）=="
T4="t-mysql-$S"; G4="g-mysql-$S"; newtopic "$T4"
M "TRUNCATE payment_effect;"
$MQ -mode produce -topic "$T4" -n 20 -v=false
$MQ -mode consume -topic "$T4" -group "$G4" -dedup mysql -commit-every 5 -crash-at 12 || true
sleep 6
$MQ -mode consume -topic "$T4" -group "$G4" -dedup mysql -commit-every 5 -idle 5s
rows payment_effect

# ---------------------------------------------------------------- 实验 5
echo
echo "== 5. 原子性：两个消费者同时抢同一个去重位 =="
$MQ -mode race -backend redis -rounds 20 -topic "race-$S"
echo
$MQ -mode race -backend mysql -rounds 20

# ---------------------------------------------------------------- 实验 6
echo
echo "== 6. 毒消息：无限重试 vs 重试上限 + 死信（100 条，第 7 条是坏 JSON）=="
T5="t-poison-$S"; newtopic "$T5"; newtopic "$T5-dlq"
$MQ -mode produce -topic "$T5" -n 100 -bad-at 7 -v=false
echo "--- 6a. 无限重试：一条坏消息把整条分区卡住 ---"
G5="g-poison-inf-$S"
M "TRUNCATE payment_effect_naive;"
$MQ -mode consume -topic "$T5" -group "$G5" -dedup none -max-retry 0 -v=false >/dev/null 2>&1 &
PID=$!
sleep 8
kill -9 $PID 2>/dev/null; wait $PID 2>/dev/null
echo "    8 秒内处理完的条数 / 业务表行数:"; rows payment_effect_naive
echo "    broker 上的 lag（94 条一条都过不去）:"; lag "$G5"

echo "--- 6b. 同一份输入，重试 3 次后转死信 ---"
G6="g-poison-dlq-$S"
M "TRUNCATE payment_effect_naive;"
redis-cli -p 16379 flushdb >/dev/null
$MQ -mode consume -topic "$T5" -group "$G6" -dedup redis -max-retry 3 -commit-every 10 -limit 100
rows payment_effect_naive
echo "    broker 上的 lag:"; lag "$G6"
echo "    死信主题 $T5-dlq 里的内容（含 attempts / last_error 头）:"
K kafka-console-consumer.sh --topic "$T5-dlq" --from-beginning --max-messages 1 --timeout-ms 8000 \
  --property print.headers=true 2>/dev/null | sed 's/^/      /'

# ---------------------------------------------------------------- 实验 7
echo
echo "== 7. 超时：一条要处理 5 秒的消息，超时预算怎么设 =="
T6="t-hang-$S"; newtopic "$T6"; newtopic "$T6-dlq"
$MQ -mode produce -topic "$T6" -n 20 -hang-at 13 -hang-ms 5000 -v=false
echo "--- 7a. 超时 10s（比慢消息长）：让它慢慢成功 ---"
M "TRUNCATE payment_effect_naive;"
redis-cli -p 16379 flushdb >/dev/null
T0=$SECONDS
$MQ -mode consume -topic "$T6" -group "g-hang-slow-$S" -dedup redis -timeout 10s -commit-every 10 -limit 20 -v=false
echo "    耗时 $((SECONDS-T0)) 秒"; rows payment_effect_naive
echo "--- 7b. 超时 500ms（短于慢消息）：3 次失败后进死信，不再拖住分区 ---"
M "TRUNCATE payment_effect_naive;"
redis-cli -p 16379 flushdb >/dev/null
T0=$SECONDS
$MQ -mode consume -topic "$T6" -group "g-hang-fast-$S" -dedup redis -timeout 500ms -max-retry 3 -commit-every 10 -limit 20
echo "    耗时 $((SECONDS-T0)) 秒"; rows payment_effect_naive
echo "    broker 上的 lag:"; lag "g-hang-fast-$S"

echo
echo "== 收尾 =="
echo "    本次用的 topic 后缀: ${S}（可留作复跑对照，不影响下次运行）"

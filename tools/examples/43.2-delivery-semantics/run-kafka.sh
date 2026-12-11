#!/usr/bin/env bash
# 43.2 投递语义：Kafka 3.7.0 上的事务 / 读已提交 / fencing / 消费-处理-生产 复跑脚本。
#
# 前置：
#   1) Kafka 3.7.0（KRaft 单节点）已在 127.0.0.1:19093 启动：
#      docker run -d --name luban432-kafka -p 19093:19093 \
#        -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
#        -e KAFKA_LISTENERS=PLAINTEXT://:19093,CONTROLLER://:19094 \
#        -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:19093 \
#        -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
#        -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
#        -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19094 \
#        -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
#        -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
#        -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
#        apache/kafka:3.7.0
#   2) 每次跑都建新 topic / 新 transactional.id / 新消费组，避免历史位点与事务状态互相污染。
set -euo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod
BS=127.0.0.1:19093
S=$(date +%H%M%S)

K() { docker exec luban432-kafka "/opt/kafka/bin/$1" --bootstrap-server $BS "${@:2}"; }
newtopic() {
  K kafka-topics.sh --create --topic "$1" --partitions 1 >/dev/null
  sleep 1
}
dump() { # $1 = topic
  docker exec luban432-kafka /opt/kafka/bin/kafka-dump-log.sh \
    --files "/tmp/kafka-logs/$1-0/00000000000000000000.log" --print-data-log 2>/dev/null \
    | grep -oE "(baseOffset: [0-9]+|isTransactional: [a-z]+|isControl: [a-z]+|producerId: -?[0-9]+|baseSequence: -?[0-9]+|endTxnMarker: [A-Z]+)" \
    | paste -sd' ' - | sed 's/baseOffset/\nbaseOffset/g' | sed '/^$/d'
}

echo "== 环境 =="
K kafka-broker-api-versions.sh 2>/dev/null | head -1 | cut -c1-80 || true
docker exec luban432-kafka sh -c 'echo -n "Kafka 版本: "; ls /opt/kafka/libs | grep -oE "kafka_[0-9.]+-[0-9.]+" | head -1'

echo
echo "== 1. 生产端幂等：日志里到底有没有"序列号"可以查重 =="
IDEM="t-idem-$S"; NOIDEM="t-noidem-$S"
newtopic "$IDEM"; newtopic "$NOIDEM"
go run ./kafka -mode seed -topic "$IDEM" -n 3
go run ./kafka -mode seed -topic "$NOIDEM" -n 3 -noidem
echo "--- 开了幂等（默认）的日志 ---"; dump "$IDEM"
echo "--- 关掉幂等（DisableIdempotentWrite）的日志 ---"; dump "$NOIDEM"

echo
echo "== 2. 回滚的事务：读已提交看不到，读过未提交看得到 =="
AB="t-abort-$S"; newtopic "$AB"
go run ./kafka -mode txn -topic "$AB" -n 3 -txnid "tx-abort-$S" -end abort
sleep 2   # 等 ABORT 标记落盘，LSO 前进
echo "--- 日志物理内容（含事务标记） ---"; dump "$AB"
go run ./kafka -mode read -topic "$AB" -isolation committed
go run ./kafka -mode read -topic "$AB" -isolation uncommitted

echo
echo "== 3. 挂起的事务：读已提交的消费者被 LSO 卡住 =="
OP="t-open-$S"; newtopic "$OP"
go run ./kafka -mode seed -topic "$OP" -n 5
go run ./kafka -mode txn -topic "$OP" -n 3 -txnid "tx-open-$S" -end open -hold 20s &
sleep 6
go run ./kafka -mode read -topic "$OP" -isolation committed
go run ./kafka -mode read -topic "$OP" -isolation uncommitted
wait
sleep 2
go run ./kafka -mode read -topic "$OP" -isolation committed

echo
echo "== 4. fencing：同一个 transactional.id 的两个实例 =="
FE="t-fence-$S"; newtopic "$FE"
go run ./kafka -mode fence -topic "$FE" -txnid "tx-fence-$S"

echo
echo "== 5. 消费-处理-生产：位点在事务里 vs 事务外 =="
IN="t-in-$S"; OUT="t-out-$S"; IN2="t-in2-$S"; OUT2="t-out2-$S"
newtopic "$IN"; newtopic "$OUT"; newtopic "$IN2"; newtopic "$OUT2"
go run ./kafka -mode seed -topic "$IN" -n 20 | tail -1
echo "--- 5a. 事务版：写完输出、提交前 kill -9 ---"
go run ./kafka -mode ctp -topic "$IN" -out "$OUT" -group "g-ctp-$S" -n 20 -txnid "tx-ctp-$S" -crash || true
go run ./kafka -mode read -topic "$OUT" -isolation committed
go run ./kafka -mode read -topic "$OUT" -isolation uncommitted
echo "--- 等旧会话超时、旧事务被中止 ---"; sleep 8
echo "--- 5b. 事务版：重放 ---"
go run ./kafka -mode ctp -topic "$IN" -out "$OUT" -group "g-ctp-$S" -n 20 -txnid "tx-ctp-$S"
go run ./kafka -mode read -topic "$OUT" -isolation committed
K kafka-consumer-groups.sh --describe --group "g-ctp-$S" | tail -2

echo
echo "--- 5c. 朴素版（不开事务）：同样的崩溃 + 重放 ---"
go run ./kafka -mode seed -topic "$IN2" -n 20 | tail -1
go run ./kafka -mode ctp -naive -topic "$IN2" -out "$OUT2" -group "g-ctp2-$S" -n 20 -crash || true
go run ./kafka -mode read -topic "$OUT2" -isolation committed
sleep 8
go run ./kafka -mode ctp -naive -topic "$IN2" -out "$OUT2" -group "g-ctp2-$S" -n 20
go run ./kafka -mode read -topic "$OUT2" -isolation committed

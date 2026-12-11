#!/usr/bin/env bash
# 43.2 投递语义：at-least-once + 幂等写落到 MySQL 8.0 的复跑脚本。
#
# 前置：
#   1) Kafka 已在 127.0.0.1:19093 启动（见 run-kafka.sh 头部）；
#   2) MySQL 8.0 已启动：
#      docker run -d --name luban432-mysql -p 13317:3306 \
#        -e MYSQL_ROOT_PASSWORD=luban432 -e MYSQL_DATABASE=luban432 mysql:8.0
set -euo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod
S=$(date +%H%M%S)
DSN="root:luban432@tcp(127.0.0.1:13317)/luban432?parseTime=true"

M() { docker exec -i luban432-mysql mysql -uroot -pluban432 luban432 -N -e "$1" 2>/dev/null; }
K() { docker exec luban432-kafka "/opt/kafka/bin/$1" --bootstrap-server 127.0.0.1:19093 "${@:2}"; }

echo "== 环境 =="
echo -n "MySQL 版本: "; M "SELECT VERSION();"

echo
echo "== 建表：一张有唯一键，一张没有 =="
M "DROP TABLE IF EXISTS pay_event;        CREATE TABLE pay_event(event_id VARCHAR(32) PRIMARY KEY, amount INT, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP);"
M "DROP TABLE IF EXISTS pay_event_naive;  CREATE TABLE pay_event_naive(id BIGINT AUTO_INCREMENT PRIMARY KEY, event_id VARCHAR(32), amount INT);"
M "SHOW CREATE TABLE pay_event\G" | grep -E "PRIMARY KEY"
M "SHOW CREATE TABLE pay_event_naive\G" | grep -E "PRIMARY KEY"

T="t-pay-$S"; K kafka-topics.sh --create --topic "$T" --partitions 1 >/dev/null; sleep 1
go run ./kafka -mode seed -topic "$T" -n 20 | tail -1

echo
echo "== 1. 有唯一键：处理完、提交位点前被 kill -9，然后重放 =="
go run ./mysqlconsume -topic "$T" -group "g-db1-$S" -n 20 -dedup -crash -dsn "$DSN" || true
echo -n "崩溃后 pay_event 行数: "; M "SELECT COUNT(*) FROM pay_event;"
echo "--- 等旧会话超时 ---"; sleep 8
go run ./mysqlconsume -topic "$T" -group "g-db1-$S" -n 20 -dedup -dsn "$DSN"
echo -n "重放后 pay_event 行数: "; M "SELECT COUNT(*) FROM pay_event;"

echo
echo "== 2. 没有唯一键：同样的崩溃 + 重放 =="
go run ./mysqlconsume -topic "$T" -group "g-db2-$S" -n 20 -dedup=false -crash -dsn "$DSN" || true
echo -n "崩溃后 pay_event_naive 行数: "; M "SELECT COUNT(*) FROM pay_event_naive;"
echo "--- 等旧会话超时 ---"; sleep 8
go run ./mysqlconsume -topic "$T" -group "g-db2-$S" -n 20 -dedup=false -dsn "$DSN"
echo -n "重放后 pay_event_naive 行数 / 不同 event_id: "; M "SELECT CONCAT(COUNT(*),' / ',COUNT(DISTINCT event_id)) FROM pay_event_naive;"

echo
echo "== 3. 先提交位点、再干活（at-most-once）：崩溃 = 永久丢 =="
M "TRUNCATE pay_event;"
go run ./mysqlconsume -topic "$T" -group "g-db3-$S" -n 20 -dedup -commitfirst -crash -dsn "$DSN" || true
echo -n "pay_event 行数: "; M "SELECT COUNT(*) FROM pay_event;"
K kafka-consumer-groups.sh --describe --group "g-db3-$S" | tail -2
echo "（位点已经是 20、LAG 是 0，但业务表一行都没有：broker 认为「全部消费完」，数据永久丢了）"

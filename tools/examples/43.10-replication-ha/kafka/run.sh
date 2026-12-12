#!/usr/bin/env bash
# 三副本 Kafka：停 1 台 / 停 2 台 / acks=1 的静默丢失 / acks=all 的对照
# 前置：docker compose up -d 已经能起 6 个容器；客户端已编译为 /tmp/replha
# 跑：bash run.sh 2>&1 | tee .cache/run.log
set -uo pipefail
cd "$(dirname "$0")"

BIN=${BIN:-/tmp/replha}
K=/opt/kafka/bin
T=orders
C1=k43-1   # broker 11
C2=k43-2   # broker 12（实验里的第一任 leader）
C3=k43-3   # broker 13

kt()   { docker exec "$1" $K/kafka-topics.sh --bootstrap-server "${1}:9094" "${@:2}" 2>&1 | grep -v "WARN"; }
offs() { docker exec "$1" $K/kafka-get-offsets.sh --bootstrap-server "${1}:9094" --topic $T; }
describe() { docker exec "$1" $K/kafka-topics.sh --bootstrap-server "${1}:9094" --describe --topic $T 2>&1 | grep -v WARN | grep -E "Partition:|Configs:"; }
count() { $BIN consume -topic $T 2>&1 | tail -1; }
produce() { $BIN produce -topic $T "$@" 2>&1 | tail -2; }

echo "########## 0. 重建集群（干净的三副本） ##########"
docker compose down -v >/dev/null 2>&1
docker compose up -d >/dev/null 2>&1
sleep 20

echo "########## 1. 建主题：1 分区 3 副本，min.insync=2 ##########"
kt $C1 --create --topic $T --partitions 1 --replication-factor 3 \
  --config min.insync.replicas=2 >/dev/null
describe $C1
produce -n 10 -acks all

echo
echo "########## 2. 停 1 台：若正好是 leader 就当场切主；ISR 3→2，仍然能写 ##########"
docker stop $C3 >/dev/null
sleep 8
describe $C1
produce -n 10 -acks all
echo "读到：$(count)"

echo
echo "########## 3. 再停 1 台：ISR=1 < min.insync=2，acks=all 被拒 ##########"
docker stop $C1 >/dev/null
sleep 8
describe $C2
produce -n 1 -acks all
echo "broker 侧记录："
docker logs --since 20s $C2 2>&1 | grep -o "NotEnoughReplicasException: .*" | tail -1

echo
echo "########## 4. 同样 ISR=1，换 acks=1：200 条全部「成功」 ##########"
# 注意：此时只有 1 个副本活着，这 200 条只落在 leader 自己的磁盘上
produce -n 200 -acks 1
echo "客户端可见的位置（高水位）：$(offs $C2)  ← 200 条 ack 了，但消费者一条也读不到"

echo
echo "########## 5. leader 被 kill -9：唯一活着的副本也没了 ##########"
docker kill $C2 >/dev/null
sleep 3
sleep 5
echo "此时写入（三台 broker 全不在，只剩控制器）："
produce -n 1 -acks all

echo
echo "########## 6. 允许脏选举：让落后的副本当主，看丢多少 ##########"
docker start $C1 >/dev/null
sleep 6
describe $C1
docker exec $C1 $K/kafka-configs.sh --bootstrap-server ${C1}:9094 \
  --alter --entity-type topics --entity-name $T \
  --add-config unclean.leader.election.enable=true 2>&1 | grep -v WARN | tail -1
docker exec $C1 $K/kafka-leader-election.sh --bootstrap-server ${C1}:9094 \
  --election-type UNCLEAN --topic $T --partition 0 2>&1 | tail -1
sleep 3
describe $C1
echo "客户端之前拿到 ack 的条数：10（基线）+ 10（ISR=2）+ 200（ISR=1，acks=1）= 220"
echo "宕机后还能读到的：$(count)"

echo
echo "########## 7. 对照：干净集群 + acks=all，kill 掉 leader 一条不丢 ##########"
docker compose down -v >/dev/null 2>&1
docker compose up -d >/dev/null 2>&1
sleep 20
kt $C1 --create --topic $T --partitions 1 --replication-factor 3 \
  --config min.insync.replicas=2 >/dev/null
LEADER=$(docker exec $C1 $K/kafka-topics.sh --bootstrap-server ${C1}:9094 --describe --topic $T \
  | grep -o 'Leader: [0-9]*' | head -1 | awk '{print $2}')
echo "当前 leader：$LEADER"
produce -n 300 -acks all
echo "kill 掉 leader 对应的容器："
case $LEADER in
  11) docker kill $C1 >/dev/null ;;
  12) docker kill $C2 >/dev/null ;;
  13) docker kill $C3 >/dev/null ;;
esac
sleep 10
SURVIVOR=$([ "$LEADER" = "11" ] && echo $C2 || echo $C1)
describe $SURVIVOR
echo "读到：$(count)"

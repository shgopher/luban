#!/usr/bin/env bash
# 43.4 生产版：Kafka 3.7.0 上的消费组 / 再均衡 / 两种协议，九个场景全部真跑。
#
# 前置（容器名 luban432-kafka，端口 19093）：
#   docker run -d --name luban432-kafka -p 19093:19093 \
#     -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
#     -e KAFKA_LISTENERS=PLAINTEXT://:19093,CONTROLLER://:19094 \
#     -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:19093 \
#     -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
#     -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
#     -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19094 \
#     -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
#     -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
#     -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
#     apache/kafka:3.7.0
#
# 每个场景都用新的主题名和消费组名：历史位点会把「停顿」和「重放」两个指标弄脏。
# 消息用 stream 模式持续低速写入（每个分区 20 条/秒）：消费者一直在干活，
# 于是「某个分区断了几秒」才是真断了，而不是被同一进程里的别的分区排队堵住。
set -uo pipefail
cd "$(dirname "$0")"

BS=127.0.0.1:19093
S=$(date +%H%M%S)
LOG=".cache/run-$S"
mkdir -p "$LOG"
export GOFLAGS=-mod=mod

echo "== 环境 =="
go build -o "$LOG/kg" ./kafka || { echo "编译失败"; exit 1; }
go build -o "$LOG/an" ./analyze || { echo "编译失败"; exit 1; }
docker exec luban432-kafka sh -c 'echo -n "Kafka 版本: "; ls /opt/kafka/libs | grep -oE "kafka_[0-9.]+-[0-9.]+" | head -1'
echo "工作目录：$LOG"

K() { docker exec luban432-kafka "/opt/kafka/bin/$1" --bootstrap-server "$BS" "${@:2}"; }
newtopic() { K kafka-topics.sh --create --topic "$1" --partitions "${2:-6}" --replication-factor 1 >/dev/null; sleep 1; }
gt() { "$LOG/kg" -mode group -group "$G"; }

PIDS=()
STREAM=""
spawn() { # label balancer [额外参数...]
  local label=$1 bal=$2; shift 2
  "$LOG/kg" -mode consume -topic "$T" -group "$G" -label "$label" -balancer "$bal" \
    -trace "$LOG/trace-$TAG-$label.txt" "$@" > "$LOG/$TAG-$label.log" 2>&1 &
  PIDS+=($!)
}
start_stream() { # 持续写入多少秒
  "$LOG/kg" -mode stream -topic "$T" -parts 6 -rate 20 -for "${1}s" > "$LOG/$TAG-stream.log" 2>&1 &
  STREAM=$!
}
stop_stream() { kill -9 "$STREAM" 2>/dev/null; wait "$STREAM" 2>/dev/null; STREAM=""; }
kill_idx() { local p=${PIDS[$1]}; kill -9 "$p" 2>/dev/null; wait "$p" 2>/dev/null; }
term_idx() { local p=${PIDS[$1]}; kill -TERM "$p" 2>/dev/null; sleep 1; kill -9 "$p" 2>/dev/null; wait "$p" 2>/dev/null; }
stop_all() {
  local p
  for p in "${PIDS[@]:-}"; do kill -TERM "$p" 2>/dev/null; done
  sleep 1
  for p in "${PIDS[@]:-}"; do kill -9 "$p" 2>/dev/null; wait "$p" 2>/dev/null; done
  PIDS=()
  stop_stream
}

echo
echo "== 场景 1：位点挂在「组 × 分区」上，不挂在消费者身上 =="
T="t-own-$S"; G="g-own-$S"; TAG=own
PIDS=()
newtopic "$T" 6
start_stream 30
spawn c1 coop -session 6s -for 24s
sleep 10
gt
echo "--- c1 消费十秒后的位点 ---"
K kafka-consumer-groups.sh --describe --group "$G" 2>/dev/null | head -8
term_idx 0
sleep 1
echo "--- 换成另一个实例 c2（同一个组名）继续 ---"
spawn c2 coop -session 6s -for 12s
sleep 6
K kafka-consumer-groups.sh --describe --group "$G" 2>/dev/null | head -8
stop_all

echo
echo "== 场景 2：同一批成员变动，Eager 撤销全部分区，Cooperative 只撤销要搬的 =="
for bal in eager coop; do
  T="t-rev-$bal-$S"; G="g-rev-$bal-$S"; TAG=rev-$bal
  PIDS=()
  newtopic "$T" 6
  start_stream 30
  spawn c1 "$bal" -session 6s -for 26s
  spawn c2 "$bal" -session 6s -for 26s
  sleep 7
  gt
  echo "--- ${bal}：再起第 3 个成员，看前两个交还了哪些分区 ---"
  spawn c3 "$bal" -session 6s -for 6s
  sleep 7
  grep -h "REVOKE\|ASSIGN\|LOST" "$LOG"/$TAG-c1.log "$LOG"/$TAG-c2.log | sort | tail -8
  stop_all
  sleep 1
done

echo
echo "== 场景 3：滚动发布（优雅退出），三台机器轮流重启 =="
for bal in eager coop; do
  T="t-roll-$bal-$S"; G="g-roll-$bal-$S"; TAG=roll-$bal
  PIDS=()
  newtopic "$T" 6
  start_stream 80
  for i in 1 2 3; do spawn "c$i" "$bal" -session 6s -heartbeat 1s -for 120s; done
  sleep 6
  gt
  echo "--- 第 1 台重启 ---"
  term_idx 0
  spawn c1b "$bal" -session 6s -heartbeat 1s -for 120s
  sleep 8
  gt
  echo "--- 第 2 台重启 ---"
  term_idx 1
  spawn c2b "$bal" -session 6s -heartbeat 1s -for 120s
  sleep 8
  gt
  echo "--- 第 3 台重启 ---"
  term_idx 2
  spawn c3b "$bal" -session 6s -heartbeat 1s -for 120s
  sleep 8
  gt
  stop_all
  echo "--- ${bal}：每个成员主动交还（非空 REVOKE）几次 ---"
  for f in "$LOG"/$TAG-*.log; do
    case "$f" in *stream*) continue;; esac
    echo "  $(basename "$f" .log)：$(grep -c "REVOKE \[t-roll" "$f")"
  done
  echo "--- ${bal}：每个分区的停顿与重放（从消费轨迹算） ---"
  "$LOG/an" "$LOG"/trace-roll-$bal-c*.txt 2>/dev/null
  sleep 1
done

echo
echo "== 场景 4：手动提交时，撤销回调里不提交位点，重放多少 =="
for flag in none commit; do
  T="t-rep-$flag-$S"; G="g-rep-$flag-$S"; TAG=rep-$flag
  PIDS=()
  newtopic "$T" 6
  start_stream 30
  extra="-noauto -commit 1000000"     # 手动提交，且整个场景里一次都不提交
  [ "$flag" = commit ] && extra="$extra -commit-on-revoke"
  spawn c1 coop -session 6s -for 24s $extra
  spawn c2 coop -session 6s -for 24s $extra
  sleep 8
  term_idx 1                    # c2 正常退出，它手里的分区转给 c1
  sleep 6
  stop_all
  echo "--- $flag $([ "$flag" = commit ] && echo '（撤销回调里先提交位点）' || echo '（撤销回调里没提交位点）') ---"
  "$LOG/an" "$LOG"/trace-rep-$flag-c*.txt 2>/dev/null
  sleep 1
done

echo
echo "== 场景 5：kill -9（没机会 LeaveGroup），分区空转到会话超时 =="
T="t-crash-$S"; G="g-crash-$S"; TAG=crash
PIDS=()
newtopic "$T" 6
start_stream 40
spawn c1 coop -session 6s -heartbeat 1s -for 36s
spawn c2 coop -session 6s -heartbeat 1s -for 36s
sleep 8
gt
echo "--- $(date +%H:%M:%S) 直接 kill -9 掉 c1（会话超时 6 秒） ---"
kill_idx 0
sleep 12
grep -h "ASSIGN\|REVOKE\|LOST" "$LOG"/$TAG-c2.log | sort | tail -4
"$LOG/an" "$LOG"/trace-crash-c*.txt 2>/dev/null
stop_all

echo
echo "== 场景 6：静态成员（group.instance.id）让重启不触发再均衡 =="
T="t-static-$S"; G="g-static-$S"; TAG=static
PIDS=()
newtopic "$T" 6
start_stream 40
spawn c1 coop -session 6s -instance i1 -for 36s
spawn c2 coop -session 6s -instance i2 -for 36s
sleep 8
gt
echo "--- kill -9 掉 c1，1 秒后用同一个 instance i1 重启 ---"
kill_idx 0
sleep 1
spawn c1b coop -session 6s -instance i1 -for 26s
sleep 12
gt
echo -n "c2 看到的非空 REVOKE 事件数（静态成员应为 0）："
grep -c "REVOKE \[t-static" "$LOG"/$TAG-c2.log || true
"$LOG/an" "$LOG"/trace-static-c*.txt 2>/dev/null
stop_all

echo
echo "== 场景 7：迁移到增量协议时，混用两套会怎样 =="
echo "--- 7a：一个只有 coop，一个只有 range ---"
T="t-mix-$S"; G="g-mix-$S"; TAG=mix
PIDS=()
newtopic "$T" 6
start_stream 24
spawn m1 coop -session 6s -for 18s
sleep 4
spawn m2 eager -session 6s -for 14s
sleep 8
grep -v "加入组" "$LOG"/$TAG-m2.log | head -3
stop_all

echo "--- 7b：两个都报上（Kafka 默认配置就是这样） ---"
T="t-both-$S"; G="g-both-$S"; TAG=both
PIDS=()
newtopic "$T" 6
start_stream 24
spawn b1 both -session 6s -for 18s
sleep 4
spawn b2 both -session 6s -for 14s
sleep 6
gt
stop_all

echo
echo "== 场景 8：处理卡住 12 秒（期间不 poll），组里会发生什么 =="
T="t-slow-$S"; G="g-slow-$S"; TAG=slow
PIDS=()
newtopic "$T" 6
start_stream 40
spawn c1 coop -session 6s -heartbeat 1s -block 12s -for 26s
sleep 4
echo "--- c1 卡住期间，起第二个成员 ---"
spawn c2 coop -session 6s -heartbeat 1s -for 22s
sleep 22
echo "--- c1 自己看到的 ---"
grep -h "ASSIGN\|REVOKE\|LOST\|卡住\|最长空档" "$LOG"/$TAG-c1.log | head -12
echo "--- c2 看到的 ---"
grep -h "ASSIGN\|REVOKE\|LOST" "$LOG"/$TAG-c2.log | head -6
stop_all

echo
echo "== 场景 9：两个实例用同一个 group.instance.id =="
T="t-dup-$S"; G="g-dup-$S"; TAG=dup
PIDS=()
newtopic "$T" 6
start_stream 20
spawn d1 coop -session 6s -instance same -for 16s
sleep 5
echo "--- 同一个 instanceID 再起一个 ---"
spawn d2 coop -session 6s -instance same -for 12s
sleep 9
echo "--- 第一个实例看到的 ---"
grep -h "LOST\|错误\|REVOKE" "$LOG"/$TAG-d1.log | head -4
stop_all

echo
echo "== 全部原始日志在 $LOG/ =="

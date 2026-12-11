#!/usr/bin/env bash
# 43.9 生产版一：Kafka 的段与稀疏索引
#   真实段文件 / 真实 kafka-dump-log / 删索引后重建 / 截断日志后恢复
#
# 用法：./run-kafka.sh [all|seg|idx|dump|rebuild|truncate]
#
# 前置：apache/kafka:3.7.0，KRaft 单节点，端口 19095；数据目录挂到宿主
#       /tmp/43.9-kafka-data，这样可以直接在宿主机上动 .log/.index 文件
set -euo pipefail
cd "$(dirname "$0")"

C=luban439-kafka
PORT=19095
BIN=/opt/kafka/bin
HOSTDATA=/tmp/43.9-kafka-data    # 宿主机上看到的段目录（容器内是 /tmp/kafka-logs）
TS=$(date +%H%M%S)

kx() { docker exec "$C" bash -c "$1"; }   # 需要管道 / 通配时用
kd() { docker exec "$C" "$@"; }           # 单条命令直接执行，省掉引号地狱

wait_ready() {
  for _ in $(seq 1 60); do
    if docker exec "$C" "$BIN/kafka-topics.sh" --bootstrap-server "localhost:$PORT" --list >/dev/null 2>&1; then
      echo "broker ready"; return 0
    fi
    sleep 1
  done
  echo "broker 没起来" >&2; return 1
}

up() {
  mkdir -p "$HOSTDATA"
  if ! docker ps -a --format '{{.Names}}' | grep -qx "$C"; then
    docker run -d --name "$C" -p $PORT:$PORT -v "$HOSTDATA":/tmp/kafka-logs \
      -e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
      -e KAFKA_LISTENERS=PLAINTEXT://:$PORT,CONTROLLER://:19096 \
      -e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://127.0.0.1:$PORT \
      -e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER \
      -e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT \
      -e KAFKA_CONTROLLER_QUORUM_VOTERS=1@127.0.0.1:19096 \
      -e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 \
      -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
      -e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 \
      apache/kafka:3.7.0 >/dev/null
  else
    docker start "$C" >/dev/null
  fi
  wait_ready
}

mk_messages() { # $1=条数 $2=输出文件
  python3 - "$1" >"$2" <<'PY'
import sys
n = int(sys.argv[1])
for i in range(n):
    print('{"orderId":"ORD%08d","userId":"U%06d","payload":"%s"}' % (i, i % 5000, 'x' * 130))
PY
}

produce() { # $1=topic $2=文件 $3..=额外 producer 参数
  local t=$1 f=$2; shift 2
  docker cp "$f" "$C":/tmp/in.txt >/dev/null
  kx "cat /tmp/in.txt | $BIN/kafka-console-producer.sh --bootstrap-server localhost:$PORT --topic $t $* >/dev/null 2>&1; echo 写入完成"
}

# [0] 段调到 1 KiB：写入被直接拒掉
step0() {
  local t="st-tiny-$TS"
  echo "=== [0] 把段调到 1 KiB：写入直接被拒 ==="
  kd "$BIN/kafka-topics.sh" --bootstrap-server "localhost:$PORT" --create --topic "$t" \
    --partitions 1 --replication-factor 1 --config segment.bytes=1024 2>&1 | tail -1
  python3 -c "
for i in range(200):
    print('{\"orderId\":\"ORD%06d\",\"payload\":\"%s\"}' % (i, 'x'*160))
" > /tmp/st-tiny.txt
  docker cp /tmp/st-tiny.txt "$C":/tmp/in.txt >/dev/null
  kx "cat /tmp/in.txt | $BIN/kafka-console-producer.sh --bootstrap-server localhost:$PORT --topic $t 2>&1 | grep -m1 -E 'ERROR|RecordBatch'"
  echo
}

# [1] 32 KiB 段：600 条消息 → 4 个段，文件名 = baseOffset
step1() {
  local t="st-seg-$TS"
  echo "=== [1] segment.bytes=32768：600 条 196 B 消息滚出 4 个段 ==="
  kd "$BIN/kafka-topics.sh" --bootstrap-server "localhost:$PORT" --create --topic "$t" \
    --partitions 1 --replication-factor 1 --config segment.bytes=32768 2>&1 | tail -1
  python3 -c "
for i in range(600):
    print('{\"orderId\":\"ORD%06d\",\"payload\":\"%s\"}' % (i, 'x'*160))
" > /tmp/st-seg.txt
  produce "$t" /tmp/st-seg.txt
  echo "--- 段目录：一个段 = 一对同名文件，文件名就是 baseOffset ---"
  ls -l "$HOSTDATA/$t-0" | grep -E 'log$|index$' | awk '{print $5"\t"$NF}'
  echo "--- 每段的批次数（dump-log 里一条 baseOffset 行 = 一个批次）---"
  for f in "$HOSTDATA/$t-0"/*.log; do
    printf "%s: %s 个批次\n" "$(basename "$f")" \
      "$(kd "$BIN/kafka-dump-log.sh" --files "/tmp/kafka-logs/$t-0/$(basename "$f")" 2>/dev/null | grep -c baseOffset)"
  done
  echo
}

# [2] 1 MiB 段 + 小批次：稀疏索引落到“每 4 KiB 一项”
step2() {
  local t="st-idx-$TS"
  echo "=== [2] segment.bytes=1048576：2.4 万条消息，量一量稀疏索引 ==="
  kd "$BIN/kafka-topics.sh" --bootstrap-server "localhost:$PORT" --create --topic "$t" \
    --partitions 1 --replication-factor 1 --config segment.bytes=1048576 2>&1 | tail -1
  mk_messages 24000 /tmp/st-idx.txt
  produce "$t" /tmp/st-idx.txt --producer-property batch.size=1024 --producer-property linger.ms=5
  echo "--- 段文件：.log 与 .index 成对出现；活动段的 .index 是预分配的 10 MiB ---"
  ls -l "$HOSTDATA/$t-0" | grep -E 'log$|index$' | awk '{print $5"\t"$NF}'
  echo "--- 逐段解码 .index 的 8 字节项 ---"
  go run ./kafkainspect -dir "$HOSTDATA/$t-0" -show 3
  echo "TOPIC_IDX=$t" > /tmp/43.9-kafka-context
}

topic_idx() { cut -d= -f2 /tmp/43.9-kafka-context 2>/dev/null; }

# [3] 把索引摊开看：kafka-dump-log 直接打印每一项
step3() {
  local t; t=$(topic_idx)
  [ -n "$t" ] || { echo "先跑 idx 步"; return 1; }
  local f="$HOSTDATA/$t-0/$(ls "$HOSTDATA/$t-0" | grep -m1 '\.index$')"
  echo "=== [3] 一个段的 .index 逐项打印（每项 8 B）==="
  echo "文件：$(basename "$f")"
  kd "$BIN/kafka-dump-log.sh" --files "/tmp/kafka-logs/$t-0/$(basename "$f")" 2>&1 | sed -n '1,6p'
  echo "…共 $(kd "$BIN/kafka-dump-log.sh" --files "/tmp/kafka-logs/$t-0/$(basename "$f")" 2>&1 | wc -l | tr -d ' ') 行（含 1 行文件头）"
  echo
  echo "--- 对照同一段的日志：索引项落在批次边界上 ---"
  kd "$BIN/kafka-dump-log.sh" --files "/tmp/kafka-logs/$t-0/$(basename "${f%.index}").log" --index-sanity-check 2>&1 \
    | grep baseOffset | sed -E 's/ CreateTime.*size:/ size:/;s/ magic.*isvalid/isvalid/' | sed -n '1,4p'
  echo
}

# [4] 索引是派生的：删掉 .index 重启，broker 自己重建
step4() {
  local t; t=$(topic_idx)
  [ -n "$t" ] || { echo "先跑 idx 步"; return 1; }
  echo "=== [4] 删掉段 0 的 .index 与 .timeindex，重启后自动重建 ==="
  echo "删掉：00000000000000000000.index 与 00000000000000000000.timeindex"
  rm -f "$HOSTDATA/$t-0/00000000000000000000.index" "$HOSTDATA/$t-0/00000000000000000000.timeindex"
  echo "--- 删完的段 0 目录 ---"
  ls -l "$HOSTDATA/$t-0" | grep ' 00000000000000000000' | awk '{print $5"\t"$NF}'
  echo "--- 重启 broker ---"
  docker stop "$C" >/dev/null; docker start "$C" >/dev/null
  wait_ready
  echo "--- broker 日志里的重建动作 ---"
  docker logs "$C" 2>&1 | grep -iE "rebuild.*index|Rebuilding index" | tail -2 || true
  echo "--- 重建后的段 0 目录 ---"
  ls -l "$HOSTDATA/$t-0" | grep ' 00000000000000000000' | awk '{print $5"\t"$NF}'
  echo "--- 重建出来的索引项（应与删之前一致）---"
  kd "$BIN/kafka-dump-log.sh" --files "/tmp/kafka-logs/$t-0/00000000000000000000.index" 2>&1 | sed -n '1,4p'
  echo "--- 终点 offset 有没有变 ---"
  kd "$BIN/kafka-get-offsets.sh" --bootstrap-server "localhost:$PORT" --topic "$t" 2>&1 | tail -1
  echo
}

# [5] 日志是源：硬杀 + 截断 .log，重启时把尾部当损坏截掉，末尾 offset 变小
step5() {
  local t; t=$(topic_idx)
  [ -n "$t" ] || { echo "先跑 idx 步"; return 1; }
  echo "=== [5] 硬杀 + 截断 .log：重启时按“损坏”截掉尾部 ==="
  local last; last=$(ls "$HOSTDATA/$t-0"/*.log | tail -1)
  local size; size=$(stat -f%z "$last")
  echo "截断前：$(basename "$last") = $size B"
  echo "终点 offset：$(kd "$BIN/kafka-get-offsets.sh" --bootstrap-server "localhost:$PORT" --topic "$t" 2>&1 | tail -1)"
  echo "硬杀 broker（等同掉电，不留 clean shutdown 文件）"
  docker kill -s KILL "$C" >/dev/null 2>&1 || true
  sleep 2
  echo "clean shutdown 文件数：$(ls "$HOSTDATA" | grep -c cleanshutdown || true)"
  local cut=$((size * 2 / 3))
  cp "$last" /tmp/43.9-last.log
  head -c "$cut" /tmp/43.9-last.log > "$last"
  echo "把 $(basename "$last") 从 $size B 截到 $cut B（故意砍在一个批次中间）"
  docker start "$C" >/dev/null
  wait_ready
  echo "--- 恢复后 ---"
  docker logs "$C" 2>&1 | grep -E "Corruption found in segment" | grep "$t" | tail -1
  echo "段文件现在：$(stat -f%z "$last") B"
  local end; end=$(kd "$BIN/kafka-get-offsets.sh" --bootstrap-server "localhost:$PORT" --topic "$t" 2>&1 | tail -1 | awk -F: '{print $3}')
  echo "终点 offset：$t:0:${end}（少了 $((24000 - end)) 条）"
  echo "最后保留的批次："
  kd "$BIN/kafka-dump-log.sh" --files "/tmp/kafka-logs/$t-0/$(basename "$last")" 2>&1 \
    | grep baseOffset | tail -1 | sed -E 's/ CreateTime.*size:/ size:/;s/ magic.*isvalid/isvalid/'
  echo
}

up
echo "Kafka $(kd "$BIN/kafka-topics.sh" --version 2>/dev/null | awk '{print $NF}') · 容器 $C · 数据目录 ${HOSTDATA}（容器内 /tmp/kafka-logs）"
echo
case "${1:-all}" in
  seg) step0; step1 ;;
  idx) step2 ;;
  dump) step3 ;;
  rebuild) step4 ;;
  truncate) step5 ;;
  all) step0; step1; step2; step3; step4; step5 ;;
  *) echo "用法：$0 [all|seg|idx|dump|rebuild|truncate]"; exit 2 ;;
esac

#!/usr/bin/env bash
# 43.7 生产版一：RocketMQ 5.3.1 的延迟消息 / 定时消息实验
# 用法：./run-rocketmq.sh [levels|timer|limit|burst|restart|up|all]
set -euo pipefail
cd "$(dirname "$0")"

NS=rmq437-ns
BROKER=rmq437-broker
NET=rmq437

up() {
  docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
  if ! docker ps --format '{{.Names}}' | grep -qx "$NS"; then
    docker run -d --name "$NS" --network "$NET" -p 9876:9876 apache/rocketmq:5.3.1 sh mqnamesrv >/dev/null
    echo "nameserver 启动中…"
    for _ in $(seq 1 30); do
      docker logs "$NS" 2>&1 | grep -q "boot success" && break
      sleep 2
    done
  fi
  if ! docker ps --format '{{.Names}}' | grep -qx "$BROKER"; then
    # 这台机器 Docker 只分到约 4G 内存，broker 默认 8G 堆会被 OOM 杀掉，必须限堆
    docker run -d --name "$BROKER" --network "$NET" -p 10911:10911 -p 10909:10909 \
      -v "$PWD/conf:/home/rocketmq/conf-ext" \
      -e "NAMESRV_ADDR=$NS:9876" \
      -e "JAVA_OPT_EXT=-Xms512m -Xmx1024m -Xmn384m -XX:MaxDirectMemorySize=512m" \
      apache/rocketmq:5.3.1 sh mqbroker -c /home/rocketmq/conf-ext/broker.conf >/dev/null
    echo "broker 启动中…"
    for _ in $(seq 1 40); do
      docker logs "$BROKER" 2>&1 | grep -q "boot success" && break
      sleep 2
    done
  fi
  docker logs "$BROKER" 2>&1 | grep -q "boot success" && echo "broker ready: 127.0.0.1:10911"
  # topic 必须预建：消费端先订阅、topic 不存在时会直接 panic（route info not found）
  docker exec "$BROKER" sh -c 'cd /home/rocketmq/rocketmq-5.3.1/bin &&
    ./mqadmin updateTopic -n '"$NS"':9876 -c DefaultCluster -t delay-437 -r 4 -w 4' >/dev/null 2>&1 || true
}

run() {
  local mode=$1 out=$2
  echo "=== mode=$mode → $out"
  go run ./rocketmq -mode "$mode" 2>&1 | grep -v "level=info" > "$out" || true
  tail -5 "$out"
}

case "${1:-all}" in
  up) up ;;
  levels) up; run levels raw-levels.txt ;;
  timer)  up; run timer  raw-timer.txt ;;
  limit)  up; run limit  raw-limit.txt ;;
  burst)  up; run burst  raw-burst.txt ;;
  restart)
    up
    echo "=== restart：发 75 秒后的定时消息，15 秒后重启 broker"
    go run ./rocketmq -mode restart 2>&1 | grep -v "level=info" > raw-restart.txt &
    local_pid=$!
    sleep 15
    echo "重启 broker @ $(date +%H:%M:%S)"
    docker restart "$BROKER" >/dev/null
    wait "$local_pid" || true
    tail -20 raw-restart.txt
    ;;
  all)
    up
    run levels raw-levels.txt
    run timer  raw-timer.txt
    run limit  raw-limit.txt
    run burst  raw-burst.txt
    ;;
  *) echo "未知参数：$1"; exit 1 ;;
esac

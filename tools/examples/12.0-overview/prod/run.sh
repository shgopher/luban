#!/bin/sh
# 12 章概论生产版：起真实 HTTP 调度服务，跑六条路径，最后停进程。
# 用法：sh run.sh            （好配置路径）
#      sh run.sh bad          （只跑坏配置失败路径，不监听）
set -u
PORT=18090
BASE="http://127.0.0.1:${PORT}"
case "${1:-}" in
bad)
  echo "== 失败路径：坏配置必须拒绝启动 =="
  chmod 600 config.wild.env config.observe.env
  ./server -config config.wild.env;    echo "wild exit=$?"
  ./server -config config.observe.env; echo "observe exit=$?"
  cp config.good.env config.loose.env; chmod 644 config.loose.env
  ./server -config config.loose.env;   echo "loose exit=$?"
  exit 0
  ;;
esac

echo "== 0 基线：好配置启动 =="
./server -config config.good.env &
PID=$!
for i in 1 2 3 4 5 6 7 8 9 10; do
  curl -s -o /dev/null "${BASE}/health" && break
  sleep 0.2
done

echo "== 1 放置：资源向量过滤（a、b 各 4 核 8192M）=="
curl -s -X POST "${BASE}/place" -H 'Content-Type: application/json' \
  -d '{"id":"t1","cpu":3,"mem":1024,"prio":"low"}'
curl -s "${BASE}/state"

echo "== 2 放不下：总量够、单机不够则 409 =="
curl -s -X POST "${BASE}/place" -H 'Content-Type: application/json' \
  -d '{"id":"big","cpu":8,"mem":512,"prio":"low"}' -w 'status=%{http_code}\n'

echo "== 3 公平：主导份额把二维压成一维 =="
curl -s "${BASE}/fair"

echo "== 4 抢占：高优放不下时只杀低优 =="
# a 已被 t1(3 核) 占去 3 核、b 空闲；再用 t2 占满 b，此时两节点都放不下 4 核高优
curl -s -X POST "${BASE}/place" -H 'Content-Type: application/json' \
  -d '{"id":"t2","cpu":4,"mem":1024,"prio":"low"}' >/dev/null
curl -s "${BASE}/state"
curl -s -X POST "${BASE}/place" -H 'Content-Type: application/json' \
  -d '{"id":"hi","cpu":4,"mem":1024,"prio":"high"}'

echo "== 5 回退：释放高优，资源归位 =="
curl -s -X POST "${BASE}/release?id=hi"
curl -s "${BASE}/state"

kill "$PID" 2>/dev/null
wait "$PID" 2>/dev/null
echo "stopped"

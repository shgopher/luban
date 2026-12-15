#!/bin/sh
# 12.3 生产版：起 offer 协议服务 → 跑四条路径 → 打印账本 → 停服务
# 用法：sh run.sh              默认端口 18093
#       PORT=18094 sh run.sh   端口冲突时改端口
# 逻辑时钟由 /tick 推进，所有回显确定；服务只监听回环，不对外开放。
set -eu
cd "$(dirname "$0")"
PORT="${PORT:-18093}"
export PORT
B="http://127.0.0.1:$PORT"
BIN="./offer-server"

go build -o "$BIN" .
"$BIN" >/dev/null 2>&1 &
PID=$!
# 退出时停掉本次启动的服务（只停自己起的 PID，不碰其它进程）
trap 'kill "$PID" 2>/dev/null || true' EXIT INT TERM

# 等服务就绪，最多 5 秒
i=0
while [ "$i" -lt 50 ]; do
  if curl -s --noproxy '*' "$B/ledger" >/dev/null 2>&1; then break; fi
  i=$((i+1)); sleep 0.1
done

echo "=== 1) allocator 生成 offer#1（8 核，TTL=10），框架在 TTL 内接受 ==="
curl -s --noproxy '*' -X POST "$B/allocate?cores=8&ttl=10"
curl -s --noproxy '*' -X POST "$B/accept?id=1"

echo "=== 2) 重复接受 offer#1 → 409 状态冲突 ==="
curl -s --noproxy '*' -w 'HTTP %{http_code}\n' -X POST "$B/accept?id=1"

echo "=== 3) offer#2 用不上，框架立即 decline 归还 ==="
curl -s --noproxy '*' -X POST "$B/allocate?cores=4&ttl=10"
curl -s --noproxy '*' -X POST "$B/decline?id=2"

echo "=== 4) offer#3 过期后框架才来接受 → 410 ==="
curl -s --noproxy '*' -X POST "$B/allocate?cores=4&ttl=2"
curl -s --noproxy '*' -o /dev/null -X POST "$B/tick"
curl -s --noproxy '*' -o /dev/null -X POST "$B/tick"
curl -s --noproxy '*' -o /dev/null -X POST "$B/tick"
curl -s --noproxy '*' -w 'HTTP %{http_code}\n' -X POST "$B/accept?id=3"

echo "=== 5) 接受不存在的 offer#99 → 404 ==="
curl -s --noproxy '*' -w 'HTTP %{http_code}\n' -X POST "$B/accept?id=99"

echo "=== 6) 账本 ==="
curl -s --noproxy '*' "$B/ledger"

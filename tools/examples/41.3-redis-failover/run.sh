#!/bin/bash
# 一键跑完一次主从切换实测。
#
#   ./run.sh                     # 哨兵默认参数（down-after 30000 / failover-timeout 180000）
#   ./run.sh 5000 10000          # 调优参数
#   ./run.sh 5000 10000 60 8     # 追加：压测时长（秒）、就绪后多久 kill（秒）
#
# 产出：out-app.txt（压测程序输出）、out-sentinel.txt（哨兵事件时间线）、raw.txt（两者合并）
set -euo pipefail
cd "$(dirname "$0")"

DOWN_AFTER="${1:-30000}"
FAILOVER_TIMEOUT="${2:-180000}"
DUR="${3:-60}"
WARM="${4:-8}"

./up.sh "$DOWN_AFTER" "$FAILOVER_TIMEOUT"

rm -f ready killed_at app out-app.txt out-sentinel.txt raw.txt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o app .

APP_ARGS="-dur=${DUR}s -warm=${WARM}s" docker compose --profile app up -d app >/dev/null

for _ in $(seq 1 150); do
  [ -f ready ] && break
  sleep 0.2
done
if [ ! -f ready ]; then
  echo "压测程序没就绪，容器日志：" >&2
  docker logs f413-app >&2 || true
  exit 1
fi

sleep "$WARM"
# macOS 的 date 不支持 %3N，用 python 取 epoch 毫秒；先取时刻再 kill，误差在 100ms 内
T0=$(python3 -c 'import time; print(int(time.time()*1000))')
docker kill f413-master >/dev/null
echo "$T0" > killed_at
echo "主库已在 $(date -u +%H:%M:%S) UTC 被 kill（killed_at=${T0}）"

docker wait f413-app >/dev/null
docker logs f413-app > out-app.txt 2>&1
docker logs -t f413-sentinel1 > /tmp/f413-sentinel1.log 2>&1

python3 - "$DOWN_AFTER" "$FAILOVER_TIMEOUT" <<'PY' > out-sentinel.txt
import re, sys, datetime

down_after, failover_timeout = sys.argv[1], sys.argv[2]
kill_ms = int(open("killed_at").read().strip())
kill = datetime.datetime.fromtimestamp(kill_ms / 1000, datetime.timezone.utc)

want = ("+sdown", "+odown", "+try-failover", "+elected-leader", "+failover-state-select-slave",
        "+selected-slave", "+failover-state-send-slaveof-noone", "+switch-master",
        "+slave-reconf-sent", "+slave-reconf-done", "-dup-sentinel", "+reset-master")
print(f"哨兵 down-after-milliseconds={down_after}，failover-timeout={failover_timeout}")
print("相对 kill 的时刻 | 事件")
print("---|---")
rows = []
for line in open("/tmp/f413-sentinel1.log", encoding="utf-8", errors="replace"):
    m = re.match(r"^(\S+Z)\s+(.*)$", line.strip())
    if not m:
        continue
    ts, msg = m.group(1), m.group(2)
    if not any(w in msg for w in want):
        continue
    t = datetime.datetime.fromisoformat(ts.replace("Z", "+00:00"))
    rows.append((t, msg))

seen = set()
for t, msg in rows:
    key = (t, msg)
    if key in seen:
        continue
    seen.add(key)
    d = (t - kill).total_seconds()
    # 只留切换窗口前后的事件
    if d < -2 or d > 90:
        continue
    # 哨兵日志形如「1:X 12 Dec 2026 05:07:17.158 # +sdown master ...」，事件在 # 之后
    short = msg.split("#", 1)[1].strip() if "#" in msg else msg
    short = re.sub(r"\s+", " ", short)[:110]
    print(f"{d:+.2f}s | {short}")
PY

{
  echo "# ./run.sh ${DOWN_AFTER} ${FAILOVER_TIMEOUT} ${DUR} ${WARM}"
  echo "# 环境：redis:7.4-alpine × 5（1 主 2 从 3 哨兵，quorum 2），go-redis v9.7.0"
  echo
  echo "## 压测程序输出（docker logs f413-app）"
  cat out-app.txt
  echo
  echo "## 哨兵事件时间线（docker logs -t f413-sentinel1，相对 kill 时刻）"
  cat out-sentinel.txt
} > raw.txt

cat raw.txt

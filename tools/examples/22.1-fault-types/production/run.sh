#!/bin/sh
# 22.1 生产版一键复跑：只起自己的四个进程，结束时只关闭这四个进程。
set -e
cd "$(dirname "$0")"
go build -o /tmp/luban221-prod .

cleanup() {
  for p in 56221 56222 56223 56224; do
    curl -s --noproxy '*' "http://127.0.0.1:$p/shutdown" >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT

/tmp/luban221-prod -mode server -port 56221 -az A >/tmp/luban221-A.log 2>&1 &
PID_A=$!
/tmp/luban221-prod -mode server -port 56222 -az B >/tmp/luban221-B.log 2>&1 &
PID_B=$!
/tmp/luban221-prod -mode server -port 56223 -az C -byz >/tmp/luban221-C.log 2>&1 &
PID_C=$!
/tmp/luban221-prod -mode server -port 56224 -az D >/tmp/luban221-D.log 2>&1 &
PID_D=$!

for p in 56221 56222 56223 56224; do
  i=0
  until curl -fsS --noproxy '*' "http://127.0.0.1:$p/health" >/dev/null 2>&1; do
    i=$((i+1))
    [ "$i" -gt 30 ] && { echo "health timeout on $p"; exit 1; }
    sleep 0.1
  done
done
echo "=== health ==="
for p in 56221 56222 56223 56224; do
  printf '%s ' "$p"
  curl -fsS --noproxy '*' "http://127.0.0.1:$p/health"
  echo
done

echo
echo "=== 五类故障 ==="
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case crash
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case reset
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case omit
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case reset
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case timing
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case byzantine
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case stale

echo
echo "=== 失败路径与可退 ==="
/tmp/luban221-prod -mode client -case dryrun; echo "dryrun rc=$?"
/tmp/luban221-prod -mode client -case badport || echo "badport rc=$?"
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case badfault || echo "badfault rc=$?"
/tmp/luban221-prod -mode client -ports 56221,56222,56223,56224 -case correlated; echo "correlated rc=$?"

wait "$PID_A" 2>/dev/null || true
wait "$PID_B" 2>/dev/null || true
wait "$PID_C" 2>/dev/null || true
wait "$PID_D" 2>/dev/null || true

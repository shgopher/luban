#!/bin/bash
# 四个节点用真 HTTP 进程跑关键路径；只启动本脚本自己的子进程，退出时只回收这些 PID。
set -u
cd "$(dirname "$0")" || exit 2
PORT_BASE=${PORT_BASE:-58310}
HMAC_KEY=${HMAC_KEY:-luban2113-demo-key}
VIEW=${VIEW:-1}
WATERMARK_HI=${WATERMARK_HI:-200}
BIN=${TMPDIR:-/tmp}/luban2113-pbft-node-$$
PIDS=""
export PORT_BASE HMAC_KEY VIEW WATERMARK_HI

go build -o "${BIN}" . || exit 2
"${BIN}" check || exit 2

for id in 0 1 2 3; do
  NODE_ID=${id} "${BIN}" node >>"${TMPDIR:-/tmp}/luban2113-node-${id}-$$.log" 2>&1 &
  PIDS="${PIDS} $!"
done
trap 'kill ${PIDS} 2>/dev/null || true' EXIT

ready=0
for attempt in 1 2 3 4 5 6 7 8 9 10; do
  if curl --noproxy '*' -fsS "http://127.0.0.1:${PORT_BASE}/health" >/dev/null 2>&1 && \
     curl --noproxy '*' -fsS "http://127.0.0.1:$((PORT_BASE + 1))/health" >/dev/null 2>&1 && \
     curl --noproxy '*' -fsS "http://127.0.0.1:$((PORT_BASE + 2))/health" >/dev/null 2>&1 && \
     curl --noproxy '*' -fsS "http://127.0.0.1:$((PORT_BASE + 3))/health" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.2
done
if [ "${ready}" -ne 1 ]; then
  echo "四个节点未能同时启动；查看 ${TMPDIR:-/tmp}/luban2113-node-*-$$.log"
  exit 3
fi

"${BIN}" client

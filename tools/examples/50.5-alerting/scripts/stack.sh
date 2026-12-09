#!/usr/bin/env bash
# 50.5 告警实验：启动三台结算实例 + webhook 接收端，前台等待，Ctrl-C 退出。
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p .cache

./.cache/service -addr :9200 -instance a -err 0.002 >.cache/svc-a.log 2>&1 &
./.cache/service -addr :9201 -instance b -err 0.002 >.cache/svc-b.log 2>&1 &
./.cache/service -addr :9202 -instance c -err 0.002 >.cache/svc-c.log 2>&1 &
./.cache/notify -addr :9300 >.cache/notify.log 2>&1 &

trap 'kill $(jobs -p) 2>/dev/null || true' EXIT INT TERM
echo "checkout a/b/c on :9200/:9201/:9202, webhook on :9300"
wait

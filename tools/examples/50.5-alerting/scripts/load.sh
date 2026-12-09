#!/usr/bin/env bash
# 50.5 告警实验：给三台结算实例灌流量（每台 40 rps，持续 15 分钟）。
set -euo pipefail
cd "$(dirname "$0")/.."
for p in 9200 9201 9202; do
  ./.cache/loadgen -base "http://127.0.0.1:$p" -rps 40 -dur 15m >".cache/load-$p.log" 2>&1 &
done
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT INT TERM
wait

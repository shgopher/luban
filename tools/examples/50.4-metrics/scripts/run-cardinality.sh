#!/usr/bin/env bash
# 第二轮：基数爆炸与治理（D 实例带 5 万个 user_id）
# 用法：先起 D，再 prom.sh prometheus-leak.yml，等 20s 后跑本脚本。
set -euo pipefail
q() { echo "### $1"; python3 scripts/query.py "$1"; echo; }

q 'up{job="leak"}'
q 'prometheus_tsdb_head_series'
q 'count(http_requests_by_user_total)'
q 'count by (__name__) ({__name__=~"http_requests_by_user_total|http_requests_total"})'
q 'scrape_duration_seconds{job="leak"}'
echo "== /metrics 体积（字节）"
curl -s http://127.0.0.1:9104/metrics | wc -c

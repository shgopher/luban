#!/usr/bin/env bash
# 把容器里的 spans.jsonl 取出来（等 2 秒让 batch/flush 落盘）。
set -euo pipefail
dir="$(cd "$(dirname "$0")/.." && pwd)"
sleep 2
mkdir -p "$dir/.cache"
docker cp otel503:/data/spans.jsonl "$dir/.cache/spans.jsonl"
wc -l < "$dir/.cache/spans.jsonl" | xargs echo "取回 spans.jsonl 行数:"

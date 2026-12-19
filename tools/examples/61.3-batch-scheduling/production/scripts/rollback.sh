#!/bin/bash
# 可退：把 ADS 的 current 指针恢复到上一次成功发布的版本
set -euo pipefail
base="/work/data"
if [ ! -f "$base/ads/prev.txt" ]; then
  echo "ROLLBACK_FAIL: no prev.txt"
  exit 1
fi
prev=$(cat "$base/ads/prev.txt")
echo "$prev" > "$base/ads/current.txt"
echo "ROLLBACK OK current=$prev label=rollback"
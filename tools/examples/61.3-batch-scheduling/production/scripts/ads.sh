#!/bin/bash
# ADS：校验金额合计 > 0 后发布，发布前把当前版本写入 prev 供回滚
set -euo pipefail
ds="$1"
base="/work/data"
src="$base/dws/orders/$ds/summary.csv"
out="$base/ads/report/$ds"
total=$(awk -F, 'NR>1 {s+=$3} END {print s+0}' "$src")
if [ "$total" -le 0 ]; then
  echo "ADS_VALIDATE_FAIL ds=$ds total=$total; keep current=$(cat "$base/ads/current.txt" 2>/dev/null || echo none)"
  exit 1
fi
mkdir -p "$out"
cp "$src" "$out/report.csv"
cur=$(cat "$base/ads/current.txt" 2>/dev/null || echo "")
if [ -z "$cur" ] || [[ "$ds" > "$cur" ]]; then
  [ -n "$cur" ] && echo "$cur" > "$base/ads/prev.txt"
  echo "$ds" > "$base/ads/current.txt"
  echo "ADS_PUBLISH ds=$ds total=$total current=$ds"
else
  echo "ADS_PUBLISH ds=$ds total=$total current=$cur history=1"
fi
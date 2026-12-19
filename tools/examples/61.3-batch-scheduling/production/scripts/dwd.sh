#!/bin/bash
# DWD：清洗订单（去掉金额<=0 的行）。2026-12-17 第一次故意失败，演示重试。
set -euo pipefail
ds="$1"
base="/work/data"
src="$base/ods/orders/$ds/orders.csv"
out="$base/dwd/orders/$ds"
stamp="/work/state/fail_once_$ds"

if [ -f "$stamp" ] && [ ! -f "${stamp}.done" ]; then
  touch "${stamp}.done"
  echo "INJECTED FAILURE ds=$ds attempt=1"
  exit 1
fi
if [ -f "$stamp" ]; then
  echo "RETRY_OK ds=$ds attempt=2"
fi

mkdir -p "$out"
awk -F, 'NR==1 || ($3+0)>0' "$src" > "$out/orders_clean.csv"
rows=$(( $(wc -l < "$out/orders_clean.csv") - 1 ))
echo "DWD_WRITE ds=$ds rows=$rows"
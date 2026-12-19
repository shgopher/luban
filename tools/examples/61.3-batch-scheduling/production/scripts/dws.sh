#!/bin/bash
# DWS：按城市汇总金额
set -euo pipefail
ds="$1"
base="/work/data"
src="$base/dwd/orders/$ds/orders_clean.csv"
out="$base/dws/orders/$ds"
mkdir -p "$out"
awk -F, 'NR>1 {sum[$2]+=$3; cnt[$2]++} END {
  print "city,orders,amount";
  for (c in sum) printf "%s,%d,%d\n", c, cnt[c], sum[c]
}' "$src" | sort > "$out/summary.csv"
total=$(awk -F, 'NR>1 {s+=$3} END {print s+0}' "$out/summary.csv")
echo "DWS_WRITE ds=$ds cities=$(($(wc -l < "$out/summary.csv")-1)) total=$total"
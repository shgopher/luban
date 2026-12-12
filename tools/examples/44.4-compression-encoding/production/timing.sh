#!/usr/bin/env bash
# 通用压缩的 CPU 代价：同一份 8 列 CSV，三种级别各压一次，记录真实耗时。
set -uo pipefail
cd /root/luban444-lab/raw
for spec in gzip zstd3 zstd19; do
  case "$spec" in
    gzip)  /usr/bin/time -f 'gzip -9    real=%e s user=%U s sys=%S s' gzip -9 -c rows.csv > /dev/null ;;
    zstd3) /usr/bin/time -f 'zstd -3    real=%e s user=%U s sys=%S s' zstd -3 -q -c rows.csv > /dev/null ;;
    zstd19)/usr/bin/time -f 'zstd -19   real=%e s user=%U s sys=%S s' zstd -19 -q -c rows.csv > /dev/null ;;
  esac
done 2> timing.txt
cat timing.txt

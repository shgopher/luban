#!/usr/bin/env bash
# 用法：./load.sh data/transitions_bulk.csv —— 清空表并导入一份 CSV（路径相对示例根目录）
set -euo pipefail
docker exec -i luban595-pg psql -U postgres -d vsm -v ON_ERROR_STOP=1 \
  -c "TRUNCATE transitions;" \
  -c "\copy transitions (id, ts, from_state, to_state, source) FROM '/work/$1' WITH (FORMAT csv, HEADER true)"
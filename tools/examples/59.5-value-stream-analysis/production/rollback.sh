#!/usr/bin/env bash
# 回到基线：恢复基线数据 + 恢复 v1 口径视图，再出一份报告
set -euo pipefail
cd "$(dirname "$0")"
./load.sh data/transitions.csv
docker exec -i luban595-pg psql -U postgres -d vsm -1 -v ON_ERROR_STOP=1 -f /work/production/sql/view_v1.sql
echo "已回退到基线口径与基线数据："
./report.sh
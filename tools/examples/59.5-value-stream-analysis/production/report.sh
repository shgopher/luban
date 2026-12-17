#!/usr/bin/env bash
# 打印四行报告（与原理版 Go 的输出逐字对应）
set -euo pipefail
docker exec -i luban595-pg psql -U postgres -d vsm -At -v ON_ERROR_STOP=1 -f /work/production/sql/report.sql
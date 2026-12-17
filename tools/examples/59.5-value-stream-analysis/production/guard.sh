#!/usr/bin/env bash
# 用法：./guard.sh check_bulk.sql 或 ./guard.sh check_rework_gap.sql
set -euo pipefail
docker exec -i luban595-pg psql -U postgres -d vsm -At -v ON_ERROR_STOP=1 -f "/work/production/sql/$1"
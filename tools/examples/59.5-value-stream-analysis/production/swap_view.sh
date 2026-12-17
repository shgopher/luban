#!/usr/bin/env bash
# 用法：./swap_view.sh view_v2_ready.sql
# psql -1 把整份 SQL 放进一个事务：语法或执行出错就整体回滚，旧视图保持不动
set -euo pipefail
docker exec -i luban595-pg psql -U postgres -d vsm -1 -v ON_ERROR_STOP=1 -f "/work/production/sql/$1"
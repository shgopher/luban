#!/bin/sh
set -eu
PSQL="psql -X -q -v ON_ERROR_STOP=1 -U postgres -d postmortem"

echo "== 建表与写入 5 条行动项 =="
$PSQL -1 -f schema.sql
$PSQL -1 -f seed.sql
$PSQL -tAc "SELECT count(*) FROM action_item"

echo "== 失败路径 1：空话行动项被 CHECK 拦下 =="
if $PSQL -1 -f bad-action.sql 2>&1; then
  echo "UNEXPECTED PASS"
  exit 1
else
  echo "BLOCK exit 1"
fi

echo "== 失败路径 2：逾期行动项被视图查出 =="
$PSQL -1 -f overdue.sql
n=$($PSQL -tAc "SELECT count(*) FROM overdue_action")
if [ "$n" -gt 0 ]; then
  echo "overdue=$n -> BLOCK exit 1"
else
  echo "overdue=0 -> PASS"
fi

echo "== 可退：回滚迁移 =="
$PSQL -1 -f rollback.sql
$PSQL -tAc "SELECT COALESCE(to_regclass('public.action_item')::text, '已删除')"
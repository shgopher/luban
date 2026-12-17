#!/usr/bin/env bash
# 一键跑通：建库 → 入账 → 排期 → 汇总。在 luban582-sqlite 镜像里执行。
set -euo pipefail
cd /work

rm -f debts.db
sqlite3 debts.db < schema.sql
sqlite3 debts.db < seed.sql

echo "== 1. 账本里的六条债（账龄由 opened_at 现算） =="
sqlite3 -header -column debts.db \
  "SELECT id, title, kind, principal, interest, exposure, opened_at, age_months FROM v_debt ORDER BY id;"

echo
echo "== 2. 季度排期（预算 40 人日） =="
sqlite3 -header -column debts.db < plan.sql

echo
echo "== 3. 季度汇总 =="
sqlite3 -header -column debts.db < summary.sql
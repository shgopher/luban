#!/usr/bin/env bash
set -euo pipefail

DB=/work/roadmap.db
rm -f "$DB" "${DB}.bak"

sqlite3 "$DB" < schema.sql
sqlite3 "$DB" < seed.sql

echo "== 1. 波次与容量 =="
sqlite3 "$DB" < plan.sql

echo
echo "== 2. 约束检查（三项都应为 0） =="
sqlite3 "$DB" < check.sql

echo
echo "== 3. 退出标准门禁 =="
sqlite3 "$DB" < gate.sql

cp "$DB" "${DB}.bak"
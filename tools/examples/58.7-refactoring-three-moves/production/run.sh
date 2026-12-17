#!/usr/bin/env bash
# 一键跑通：建表 → 灌入问题清单 → 排阶段 → 四检查点 → 汇总。
set -euo pipefail
cd /work

rm -f refactors.db
sqlite3 refactors.db < schema.sql
sqlite3 refactors.db < seed.sql

echo "== 1. 问题清单（10 条，一条一行） =="
sqlite3 -header -column refactors.db \
  "SELECT id, title, kind, impact, urgency, weeks, owner, deadline, status FROM refactors ORDER BY id;"

echo
echo "== 2. 阶段计划（影响面 ≥ 2，救火 → 优化 → 重构，每段 ≤ 12 周） =="
sqlite3 -header -column refactors.db < plan.sql

echo
echo "== 3. 四个检查点 =="
sqlite3 -header -column refactors.db < checks.sql

echo
echo "== 4. 汇总 =="
sqlite3 -header -column refactors.db < summary.sql
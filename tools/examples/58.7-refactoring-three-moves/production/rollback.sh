#!/usr/bin/env bash
# 可退的真跑回显：缩小目标不删行 + 改坏了从备份恢复。
set -euo pipefail
cd /work

rm -f refactors.db refactors.db.bak
sqlite3 refactors.db < schema.sql
sqlite3 refactors.db < seed.sql
cp refactors.db refactors.db.bak

echo "== 可退一：缩小目标——不做重构，只做救火与优化 =="
sqlite3 refactors.db "UPDATE refactors SET status = 'dropped' WHERE kind = '重构'; SELECT id, status FROM refactors WHERE kind = '重构';"
sqlite3 -header -column refactors.db < plan.sql
sqlite3 -header -column refactors.db < summary.sql

echo
echo "== 可退二：改坏了，从备份恢复 =="
sqlite3 refactors.db "UPDATE refactors SET weeks = 30 WHERE id = 'RF-001';"
echo "-- 改坏之后："
sqlite3 -header -column refactors.db "SELECT phase, id, title, weeks, phase_weeks FROM v_plan WHERE phase = 1;"
sqlite3 -header -column refactors.db < checks.sql
cp refactors.db.bak refactors.db
echo "-- 恢复之后："
sqlite3 -header -column refactors.db "SELECT phase, id, title, weeks, phase_weeks FROM v_plan WHERE phase = 1;"
sqlite3 -header -column refactors.db < summary.sql
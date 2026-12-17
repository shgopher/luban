#!/usr/bin/env bash
# 可退的真跑回显：还完不删行（status 标记）+ 改坏了从备份恢复。
set -euo pipefail
cd /work

rm -f debts.db debts.db.bak
sqlite3 debts.db < schema.sql
sqlite3 debts.db < seed.sql
cp debts.db debts.db.bak

echo "== 可退一：还完一条，用 status 标记，不删行 =="
sqlite3 debts.db "UPDATE debts SET status = 'repaid', closed_at = '2026-12-17' WHERE id = 'DEBT-014'; SELECT id, status, closed_at FROM debts WHERE id = 'DEBT-014';"
sqlite3 -header -column debts.db < summary.sql

echo
echo "== 可退二：整库改坏了，从备份恢复 =="
sqlite3 debts.db "UPDATE debts SET principal = 999 WHERE id = 'DEBT-009';"
echo "-- 改坏之后："
sqlite3 debts.db "SELECT id, principal FROM debts WHERE id = 'DEBT-009';"
cp debts.db.bak debts.db
echo "-- 恢复之后："
sqlite3 debts.db "SELECT id, principal FROM debts WHERE id = 'DEBT-009'; SELECT COUNT(*) AS open_rows FROM debts WHERE status = 'open';"
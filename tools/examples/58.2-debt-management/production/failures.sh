#!/usr/bin/env bash
# 三条失败路径的真跑回显。在 luban582-sqlite:3.40.1 镜像里执行。
set -uo pipefail
cd /work

rm -f debts.db
sqlite3 debts.db < schema.sql
sqlite3 debts.db < seed.sql

echo "== 失败路径一：脏数据被 CHECK 约束拦下 =="
sqlite3 debts.db "INSERT INTO debts (id,title,kind,principal,interest,exposure,opened_at,owner,trigger,done_when) VALUES ('DEBT-099','本金填零的债','arch',0,3,5,'2026-12-17','x','x','x');" 2>&1 || true
sqlite3 debts.db "INSERT INTO debts (id,title,kind,principal,interest,exposure,opened_at,owner,trigger,done_when) VALUES ('DEBT-099','敞口填 9 的债','arch',5,3,9,'2026-12-17','x','x','x');" 2>&1 || true
sqlite3 debts.db "INSERT INTO debts (id,title,kind,principal,interest,exposure,opened_at,owner,trigger,done_when) VALUES ('DEBT-099','类型写 tech 的债','tech',5,3,5,'2026-12-17','x','x','x');" 2>&1 || true

echo
echo "== 失败路径二：账龄由 opened_at 现算，换 as_of 分数自动涨 =="
sqlite3 -header -column debts.db "
SELECT '2026-12-17' AS as_of,
       CAST(ROUND((julianday('2026-12-17') - julianday(opened_at)) / 30.44) AS INTEGER) AS age_months,
       ROUND(interest * exposure * (1 + CAST(ROUND((julianday('2026-12-17') - julianday(opened_at)) / 30.44) AS INTEGER) / 24.0) / principal, 2) AS score
FROM debts WHERE id = 'DEBT-014'
UNION ALL
SELECT '2027-06-17',
       CAST(ROUND((julianday('2027-06-17') - julianday(opened_at)) / 30.44) AS INTEGER),
       ROUND(interest * exposure * (1 + CAST(ROUND((julianday('2027-06-17') - julianday(opened_at)) / 30.44) AS INTEGER) / 24.0) / principal, 2)
FROM debts WHERE id = 'DEBT-014';"

echo
echo "== 失败路径三：利息填 0 的债排在最后 =="
sqlite3 debts.db "INSERT INTO debts (id,title,kind,principal,interest,exposure,opened_at,owner,trigger,done_when) VALUES ('DEBT-099','利息没量化的债','code',5,0,5,'2026-06-17','team-x','无','无');"
sqlite3 -header -column debts.db < plan.sql
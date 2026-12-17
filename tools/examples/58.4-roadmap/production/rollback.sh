#!/usr/bin/env bash
set -euo pipefail

DB=/work/roadmap.db
cp "${DB}.bak" "$DB"

echo "== 可退一：第 1 波达标后完成，第 2 波失败时退回上一波 =="
sqlite3 "$DB" "UPDATE exit_criteria SET met=1, actual='20%' WHERE wave_no=1 AND dim='traffic';
UPDATE exit_criteria SET met=1, actual='0 次/天' WHERE wave_no=1 AND dim='deps';"
sqlite3 "$DB" "UPDATE waves SET status='done' WHERE wave_no=1;
UPDATE waves SET status='active' WHERE wave_no=2;"
sqlite3 -header -column "$DB" "SELECT wave_no,status FROM waves ORDER BY wave_no;"

sqlite3 "$DB" "UPDATE items SET status='rolled_back' WHERE wave_no=2;
UPDATE waves SET status='rolled_back' WHERE wave_no=2;"
sqlite3 -header -column "$DB" "SELECT wave_no,status FROM waves ORDER BY wave_no;"
sqlite3 -header -column "$DB" "SELECT id,name,wave_no,status FROM items WHERE wave_no=2 ORDER BY id;"

echo
echo "== 可退二：误操作先在事务里试跑，确认有问题就 ROLLBACK =="
sqlite3 -header -column "$DB" \
  "BEGIN; UPDATE items SET wave_no=1 WHERE id='I-03'; SELECT id,wave_no FROM items WHERE id='I-03'; ROLLBACK; SELECT id,wave_no FROM items WHERE id='I-03';"

echo
echo "== 可退三：整库改坏，从备份恢复 =="
sqlite3 "$DB" "UPDATE items SET effort=999 WHERE id='I-01';"
sqlite3 -header -column "$DB" "SELECT id,effort FROM items WHERE id='I-01';"
cp "${DB}.bak" "$DB"
sqlite3 -header -column "$DB" "SELECT id,effort FROM items WHERE id='I-01'; SELECT COUNT(*) AS items FROM items;"
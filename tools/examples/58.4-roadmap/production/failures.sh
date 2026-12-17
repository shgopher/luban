#!/usr/bin/env bash
set -uo pipefail

DB=/work/roadmap.db

run() {
  echo "\$ $1"
  sqlite3 "$DB" "PRAGMA foreign_keys = ON; $1" 2>&1 || true
}

echo "== 失败路径一：脏数据与悬空外键 =="
run "INSERT INTO items(id,name,wave_no,effort,value) VALUES ('I-99','拆错的项目',1,0,3);"
run "INSERT INTO items(id,name,wave_no,effort,value) VALUES ('I-98','非法价值',1,2,9);"
run "INSERT INTO deps(item_id,dep_id) VALUES ('I-03','I-404');"

echo
echo "== 失败路径二：把依赖项提前到第 1 波 =="
run "UPDATE items SET wave_no = 1 WHERE id = 'I-04';"
echo "-- 重跑检查："
sqlite3 "$DB" < check.sql
run "UPDATE items SET wave_no = 2 WHERE id = 'I-04';"

echo
echo "== 失败路径三：退出标准没达标就想开第 2 波 =="
run "UPDATE waves SET status = 'done' WHERE wave_no = 1;"
run "UPDATE waves SET status = 'active' WHERE wave_no = 2;"
echo "-- 第 1 波先标 active，再跑门禁："
run "UPDATE waves SET status = 'active' WHERE wave_no = 1;"
sqlite3 "$DB" < gate.sql
#!/usr/bin/env bash
# 三条失败路径的真跑回显。在 luban587-sqlite:3.40.1 镜像里执行。
set -uo pipefail
cd /work

rm -f refactors.db
sqlite3 refactors.db < schema.sql
sqlite3 refactors.db < seed.sql

echo "== 失败路径一：脏数据被 CHECK 约束拦下 =="
sqlite3 refactors.db "INSERT INTO refactors (id,title,kind,impact,urgency,weeks,owner,deadline,benefit,depends_on) VALUES ('RF-099','影响面填 9','优化',9,2,4,'ops-李','2027-03-05','x',NULL);" 2>&1 || true
sqlite3 refactors.db "INSERT INTO refactors (id,title,kind,impact,urgency,weeks,owner,deadline,benefit,depends_on) VALUES ('RF-099','类型写成大重构','大重构',3,2,4,'ops-李','2027-03-05','x',NULL);" 2>&1 || true
sqlite3 refactors.db "INSERT INTO refactors (id,title,kind,impact,urgency,weeks,owner,deadline,benefit,depends_on) VALUES ('RF-099','没写负责人','优化',3,2,4,'','2027-03-05','x',NULL);" 2>&1 || true

echo
echo "== 失败路径二：不筛影响面，监控大屏挤进计划 =="
echo "-- 筛选后（影响面 ≥ 2）："
sqlite3 -header -column refactors.db < summary.sql
sqlite3 refactors.db "UPDATE refactors SET impact = 2 WHERE id = 'RF-010';"
echo "-- 硬塞进去（把 RF-010 影响面改成 2）："
sqlite3 -header -column refactors.db < summary.sql
sqlite3 refactors.db "UPDATE refactors SET impact = 1 WHERE id = 'RF-010';"

echo
echo "== 失败路径三：一个阶段排到 3 个月以上 =="
echo "-- 截止日写“以后”被拦："
sqlite3 refactors.db "INSERT INTO refactors (id,title,kind,impact,urgency,weeks,owner,deadline,benefit,depends_on) VALUES ('RF-011','单体重写','重构',3,1,30,'order-周','以后','重写后上线更快','RF-007');" 2>&1 || true
echo "-- 改成合法日期后插进去，新阶段变成 30 周："
sqlite3 refactors.db "INSERT INTO refactors (id,title,kind,impact,urgency,weeks,owner,deadline,benefit,depends_on) VALUES ('RF-011','单体重写','重构',3,1,30,'order-周','2027-12-31','重写后上线更快','RF-007');"
sqlite3 -header -column refactors.db "SELECT phase, id, title, weeks, phase_weeks FROM v_plan WHERE kind = '重构' ORDER BY rn;"
sqlite3 -header -column refactors.db < checks.sql
sqlite3 -header -column refactors.db < summary.sql
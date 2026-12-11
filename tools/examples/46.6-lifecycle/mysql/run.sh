#!/usr/bin/env bash
# 46.6 生产版一：分区表到期 DROP PARTITION vs 逐行 DELETE
# 起 mysql:8.0，按月分区造 120 万行，对比两条清理路线的耗时、binlog 与物理空间
set -euo pipefail

PORT=${PORT:-3466}
C=${C:-m466-mysql}
MYSQL="mysql -h127.0.0.1 -P${PORT} -uroot -proot123"
HERE=$(cd "$(dirname "$0")" && pwd)

echo "[46.6-mysql] 清理旧容器（若在）"
docker rm -f ${C} >/dev/null 2>&1 || true

echo "[46.6-mysql] 起容器 mysql:8.0，端口 ${PORT}"
docker run -d --name ${C} -p ${PORT}:3306 -e MYSQL_ROOT_PASSWORD=root123 mysql:8.0 >/dev/null

echo "[46.6-mysql] 等就绪（连续 3 次 ping 成功才继续，避开初始化期的临时实例）"
ok=0
for i in $(seq 1 60); do
  if ${MYSQL} -e 'SELECT 1' >/dev/null 2>&1; then
    ok=$((ok + 1))
    if [ ${ok} -ge 3 ]; then echo "[46.6-mysql] ready (第 ${i} 轮)"; break; fi
  else
    ok=0
  fi
  sleep 2
done
if [ ${ok} -lt 3 ]; then echo "[46.6-mysql] MySQL 未就绪，退出"; exit 1; fi

echo "[46.6-mysql] 版本与建表"
${MYSQL} -N -e "SELECT CONCAT('MySQL ', VERSION())"
${MYSQL} < ${HERE}/sql/01_create.sql

echo "[46.6-mysql] 造数：6 个月 × 20 万行（这步最慢，约 1-3 分钟）"
${MYSQL} < ${HERE}/sql/10_seed.sql

echo "[46.6-mysql] 各分区行数"
${MYSQL} -e "SELECT DATE_FORMAT(created_at, '%Y-%m') AS month, COUNT(*) AS rows_per_month FROM shop.orders GROUP BY month"

echo "[46.6-mysql] === 基线：binlog 状态 / 分区物理文件 ==="
${MYSQL} -e "SHOW BINARY LOGS"
docker exec ${C} sh -c 'ls -l /var/lib/mysql/shop/ | grep "#p#"' | awk '{printf "%s %s\n", $5, $9}'

echo "[46.6-mysql] === 路线 A：逐行 DELETE 7 月分区（20 万行）==="
${MYSQL} < ${HERE}/sql/20_delete.sql

echo "[46.6-mysql] DELETE 之后：binlog 状态 / 7 月分区物理文件还在吗"
${MYSQL} -e "SHOW BINARY LOGS"
docker exec ${C} sh -c 'ls -l /var/lib/mysql/shop/ | grep "#p#p202607"' | awk '{printf "%s %s\n", $5, $9}'

echo "[46.6-mysql] === 路线 B：DROP PARTITION 8 月分区（20 万行）==="
${MYSQL} < ${HERE}/sql/30_drop.sql

echo "[46.6-mysql] DROP 之后：binlog 状态 / 8 月分区物理文件"
${MYSQL} -e "SHOW BINARY LOGS"
docker exec ${C} sh -c 'ls -l /var/lib/mysql/shop/ | grep "#p#p202608" || echo "(p202608 的 .ibd 已被整个删除)"'

echo "[46.6-mysql] 收尾"
docker rm -f ${C} >/dev/null
echo "[46.6-mysql] 完成，容器已删"

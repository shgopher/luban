#!/usr/bin/env bash
# 43.7 生产版二：MySQL 落盘 + 扫描 + 可取消
# 用法：./run-mysql.sh
set -euo pipefail
cd "$(dirname "$0")"

docker rm -f mysql437 >/dev/null 2>&1 || true
docker run -d --name mysql437 -p 13318:3306 \
  -e MYSQL_ROOT_PASSWORD=demo -e MYSQL_DATABASE=demo -e TZ=Asia/Shanghai mysql:8.0 >/dev/null
for _ in $(seq 1 30); do
  docker exec mysql437 mysqladmin ping -uroot -pdemo 2>/dev/null | grep -q alive && break
  sleep 2
done

{
  echo "== 1. 建表 + 灌 300 条任务（20 条立刻取消）=="
  go run ./mysqlscan -mode seed

  echo
  echo "== 2. worker 第一轮：跑 40 秒，第 8 秒模拟 kill -9 =="
  go run ./mysqlscan -mode worker -for 40s -crash-after 8s -crash-gap || echo "（程序内部 os.Exit(9)，go run 会把它折成退出码 1）"

  echo
  echo "== 3. 崩溃后立刻看状态：running 的行还锁着，租约 30 秒后才可被重领 =="
  docker exec mysql437 mysql -uroot -pdemo demo -e \
    "SELECT status, COUNT(*) FROM delay_task GROUP BY status;" 2>/dev/null

  echo
  echo "== 4. worker 第二轮：跑 45 秒，把租约过期的行重新领回来 =="
  go run ./mysqlscan -mode worker -for 45s

  echo
  echo "== 5. 汇总 =="
  go run ./mysqlscan -mode verify
} | tee raw-mysql.txt

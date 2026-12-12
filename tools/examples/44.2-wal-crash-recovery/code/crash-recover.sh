#!/bin/bash
# 生产版一键实验：MySQL 8.0.46 InnoDB 真实 kill -9 崩溃恢复
# 前置：Docker 可用；镜像 mysql:8.0.46 已拉取
NAME=luban442-mysql
PW='WalLab@442'

# 等待「正式 server」监听 3306（临时 server 初始化阶段是 port: 0，会误判）
wait_ready() {
  for i in $(seq 1 90); do
    if docker logs "$NAME" 2>&1 | grep -q "ready for connections.*port: 3306"; then
      if docker exec "$NAME" mysql -uroot -p"$PW" -e "SELECT 1" >/dev/null 2>&1; then
        echo "  ready (正式 server, 第 ${i} 次检查)"
        return 0
      fi
    fi
    sleep 1
  done
  echo "  ERROR: MySQL 未就绪"; return 1
}

echo "=== [0] 重建环境（钉版 mysql:8.0.46，双一配置）==="
docker rm -f "$NAME" >/dev/null 2>&1
docker run -d --name "$NAME" \
  -e MYSQL_ROOT_PASSWORD="$PW" -p 13306:3306 \
  mysql:8.0.46 \
  --innodb-buffer-pool-size=64M \
  --innodb-flush-log-at-trx-commit=1 --sync-binlog=1 \
  --log-bin=mysql-bin --server-id=442 >/dev/null
wait_ready
echo "--- 建表并插入两条已提交记录 ---"
docker exec -i "$NAME" mysql -uroot -p"$PW" <<'SQL' 2>/dev/null
CREATE DATABASE IF NOT EXISTS waldb;
USE waldb;
DROP TABLE IF EXISTS orders;
CREATE TABLE orders (id INT PRIMARY KEY, note VARCHAR(64)) ENGINE=InnoDB;
INSERT INTO orders VALUES (1,'paid-before-crash'),(2,'paid-before-crash');
SELECT * FROM orders;
SQL
echo "--- 确认 waldb 建成 ---"
docker exec "$NAME" mysql -uroot -p"$PW" waldb -e "SELECT * FROM orders;" 2>/dev/null
echo "--- 崩溃前 LSN ---"
docker exec "$NAME" mysql -uroot -p"$PW" -e "SHOW ENGINE INNODB STATUS\G" 2>/dev/null | grep -E "Log sequence number|Log flushed up to|Last checkpoint at" | head -3

echo "=== [1] 未提交事务插入 id=3，保持连接不 commit ==="
docker exec -i "$NAME" mysql -uroot -p"$PW" waldb 2>/dev/null <<SQL &
BEGIN;
INSERT INTO orders VALUES (3,'uncommitted-should-rollback');
SELECT SLEEP(300);
SQL
BG=$!
sleep 3
echo "--- 另一会话看不到未提交的 id=3（隔离性）---"
docker exec "$NAME" mysql -uroot -p"$PW" waldb -e "SELECT * FROM orders;" 2>/dev/null

echo "=== [2] kill -9（docker kill -s KILL 向 mysqld 发 SIGKILL）==="
BEFORE_LINES=$(docker logs "$NAME" 2>&1 | wc -l)
docker kill -s KILL "$NAME" >/dev/null
sleep 2
kill "$BG" >/dev/null 2>&1
echo "--- 容器退出码（137 = 128+SIGKILL）---"
docker inspect "$NAME" --format '{{.State.ExitCode}} / OOMKilled={{.State.OOMKilled}} / Status={{.State.Status}}'

echo "=== [3] 重启，触发 InnoDB 崩溃恢复 ==="
docker start "$NAME" >/dev/null
wait_ready

echo "=== [4] 重启后的恢复日志（新增部分）==="
docker logs "$NAME" 2>&1 | tail -n +$((BEFORE_LINES + 1)) | grep -iE "crash recovery|checkpoint|rollback|recover|InnoDB init" | head -30

echo "=== [5] 崩溃后：已提交的 1,2 仍在；未提交的 3 被回滚 ==="
docker exec "$NAME" mysql -uroot -p"$PW" waldb -e "SELECT * FROM orders ORDER BY id;" 2>/dev/null

echo "=== [6] 恢复后 LSN ==="
docker exec "$NAME" mysql -uroot -p"$PW" -e "SHOW ENGINE INNODB STATUS\G" 2>/dev/null | grep -E "Log sequence number|Log flushed up to|Last checkpoint at" | head -3

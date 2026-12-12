#!/bin/bash
# 生产版环境：MySQL 8.0.46 InnoDB，双一配置（redo 提交即 fsync）
set -e
NAME=luban442-mysql
PW='WalLab@442'
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" \
  -e MYSQL_ROOT_PASSWORD="$PW" \
  -p 13306:3306 \
  mysql:8.0.46 \
  --innodb-buffer-pool-size=64M \
  --innodb-flush-log-at-trx-commit=1 \
  --sync-binlog=1 \
  --log-bin=mysql-bin \
  --server-id=442
for i in $(seq 1 60); do
  if docker exec "$NAME" mysqladmin ping -uroot -p"$PW" >/dev/null 2>&1; then
    echo "mysql ready after ${i}s"
    break
  fi
  sleep 1
done
docker exec -i "$NAME" mysql -uroot -p"$PW" <<'SQL'
CREATE DATABASE IF NOT EXISTS waldb;
USE waldb;
CREATE TABLE IF NOT EXISTS orders (id INT PRIMARY KEY, note VARCHAR(64)) ENGINE=InnoDB;
INSERT INTO orders VALUES (1,'paid-before-crash'),(2,'paid-before-crash');
SELECT * FROM orders;
SQL
echo "=== SHOW engine status: log flushed up to / last checkpoint ==="
docker exec "$NAME" mysql -uroot -p"$PW" -e "SHOW ENGINE INNODB STATUS\G" 2>/dev/null | grep -E "Log sequence number|Log flushed up to|Last checkpoint at" | head

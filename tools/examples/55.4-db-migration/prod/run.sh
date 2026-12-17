#!/usr/bin/env bash
set -u
MYSQL="docker exec -e MYSQL_PWD=root luban554-mysql mysql -uroot"
MIG="docker run --rm --network luban554-net -v /tmp/luban554/migrations:/migrations migrate/migrate:v4.18.3"
DSN="mysql://root:root@tcp(luban554-mysql:3306)/shop"

echo "=== 0. 环境 ==="
docker --version
docker run --rm mysql:8.4.3 mysqld --version
docker run --rm migrate/migrate:v4.18.3 -version

echo
echo "=== 1. 清理旧资源并启动 MySQL 8.4.3 ==="
docker rm -f luban554-mysql >/dev/null 2>&1 || true
docker network rm luban554-net >/dev/null 2>&1 || true
docker network create luban554-net
docker run -d --name luban554-mysql --network luban554-net \
  -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=shop mysql:8.4.3 >/dev/null
for i in $(seq 1 90); do
  if docker exec -e MYSQL_PWD=root luban554-mysql mysql -h127.0.0.1 -uroot -e "SELECT 1" >/dev/null 2>&1; then
    sleep 2
    if docker exec -e MYSQL_PWD=root luban554-mysql mysql -h127.0.0.1 -uroot -e "SELECT 1" >/dev/null 2>&1; then
      echo "mysql tcp ready after ${i}s"
      break
    fi
  fi
  sleep 1
done

echo
echo "=== 2. release N：baseline 建表（migrate up 1）==="
$MIG -path=/migrations -database "$DSN" up 1
$MYSQL shop -e "SELECT version, dirty FROM schema_migrations; SHOW COLUMNS FROM orders;"

echo
echo "=== 3. 写入 8 行旧数据 ==="
$MYSQL shop -e "INSERT INTO orders (id,email) VALUES
 (1,'A@Example.com'),(2,'b@example.com'),(3,'C@EXAMPLE.COM'),(4,'d@example.com'),
 (5,'E@Example.com'),(6,'f@example.com'),(7,'G@Example.com'),(8,'h@example.com');"
$MYSQL shop -e "SELECT COUNT(*) AS total FROM orders; SELECT id,email FROM orders ORDER BY id;"

echo
echo "=== 4. release N：expand 加可空新列（migrate up 1）==="
$MIG -path=/migrations -database "$DSN" up 1
$MYSQL shop -e "SELECT version, dirty FROM schema_migrations; SHOW COLUMNS FROM orders;"

echo
echo "=== 5. 双写演示：新代码在同一事务里写两列，再回滚掉演示行 ==="
$MYSQL shop -e "START TRANSACTION; INSERT INTO orders (id,email,email_norm) VALUES (9,'I@Example.com',LOWER(TRIM('I@Example.com'))); SELECT id,email,email_norm FROM orders WHERE id=9; ROLLBACK; SELECT COUNT(*) AS rows_after_rollback FROM orders;"

echo
echo "=== 6. 分批回填：每批 3 行，记录 last_id ==="
LAST=0
for n in 1 2 3 4; do
  CHANGED=$($MYSQL shop -N -e "UPDATE orders SET email_norm=LOWER(TRIM(email)) WHERE id > $LAST AND email_norm IS NULL ORDER BY id LIMIT 3; SELECT ROW_COUNT();")
  NEWLAST=$($MYSQL shop -N -e "SELECT COALESCE(MAX(id),0) FROM orders WHERE email_norm IS NOT NULL;")
  echo "batch $n: changed=$CHANGED last_id=$LAST -> $NEWLAST"
  LAST=$NEWLAST
done
$MYSQL shop -e "SELECT COUNT(*) AS total, SUM(email_norm IS NULL) AS null_new, SUM(email_norm <> LOWER(TRIM(email))) AS mismatch FROM orders;"
$MYSQL shop -e "SELECT id, email, email_norm FROM orders ORDER BY id;"

echo
echo "=== 7. 切读：只读新列，写仍双写 ==="
$MYSQL shop -e "SELECT id, email_norm FROM orders ORDER BY id;"

echo
echo "=== 8. 可退演示：独立库 shop_rb 上 expand 后 migrate down 1 ==="
$MYSQL -e "CREATE DATABASE IF NOT EXISTS shop_rb;"
DSN_RB="mysql://root:root@tcp(luban554-mysql:3306)/shop_rb"
$MIG -path=/migrations -database "$DSN_RB" up 1 >/dev/null
$MIG -path=/migrations -database "$DSN_RB" up 1
$MYSQL shop_rb -e "SELECT version, dirty FROM schema_migrations; SHOW COLUMNS FROM orders;"
$MIG -path=/migrations -database "$DSN_RB" down 1
$MYSQL shop_rb -e "SELECT version, dirty FROM schema_migrations; SHOW COLUMNS FROM orders;"

echo
echo "=== 9. 失败路径 A：旧代码还没下线就 contract ==="
$MIG -path=/migrations -database "$DSN" up 1
$MYSQL shop -e "SELECT version, dirty FROM schema_migrations; SHOW COLUMNS FROM orders;"
echo "--- 旧代码 v1 的查询 SELECT id, email FROM orders WHERE id=1 ---"
$MYSQL shop -e "SELECT id, email FROM orders WHERE id=1;" 2>&1 || true
echo "--- down 1 想把 email 加回来 ---"
$MIG -path=/migrations -database "$DSN" down 1
$MYSQL shop -e "SELECT version, dirty FROM schema_migrations; SELECT id, email FROM orders ORDER BY id LIMIT 3;"

echo
echo "=== 10. 失败路径 B：NOT NULL 且无默认值 ==="
$MYSQL shop -e "DROP TABLE IF EXISTS nn_test; CREATE TABLE nn_test (id INT PRIMARY KEY, email VARCHAR(64)); INSERT INTO nn_test (id,email) VALUES (1,'old@example.com');"
echo "--- 给有数据的表加 NOT NULL 列 ---"
$MYSQL shop -e "ALTER TABLE nn_test ADD COLUMN phone VARCHAR(32) NOT NULL;" 2>&1 || true
echo "--- 空表加 NOT NULL 列后，旧代码 INSERT 只写 id,email ---"
$MYSQL shop -e "DROP TABLE IF EXISTS nn_test; CREATE TABLE nn_test (id INT PRIMARY KEY, email VARCHAR(64)); ALTER TABLE nn_test ADD COLUMN phone VARCHAR(32) NOT NULL;"
$MYSQL shop -e "INSERT INTO nn_test (id,email) VALUES (1,'old@example.com');" 2>&1 || true

echo
echo "=== 11. 失败路径 C：有长事务时 ALTER 等元数据锁 ==="
docker exec -e MYSQL_PWD=root luban554-mysql mysql -uroot shop -e "BEGIN; SELECT id FROM orders WHERE id=1; SELECT SLEEP(6); COMMIT;" >/dev/null 2>&1 &
BG=$!
sleep 1
$MYSQL shop -e "SET SESSION lock_wait_timeout=2; ALTER TABLE orders ADD COLUMN tmp_lock INT;" 2>&1 || true
wait $BG 2>/dev/null || true

echo
echo "=== 12. 清理（只删本节创建的容器与网络）==="
docker rm -f luban554-mysql >/dev/null 2>&1 || true
docker network rm luban554-net >/dev/null 2>&1 || true
echo "cleaned: luban554-mysql / luban554-net"
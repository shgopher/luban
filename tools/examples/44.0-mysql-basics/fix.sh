#!/usr/bin/env bash
# 修复：robust 等待（初始化实例关闭后复检），完整重跑 0-6 步
set -u
cd /root/lab44

SQLFILE() {
  docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table -v 2>&1' < "$1"
}

probe() { docker exec mysql44 mysql -uroot -pLab44Root -e "SELECT 1" >/dev/null 2>&1; }

echo "== 步骤 0（重做）：完整装-起-连-验 =="
{
  docker rm -f mysql44 || true
  docker volume rm mysql44-data || true
  docker pull mysql:8.4.6 | tail -3
  docker run -d --name mysql44 \
    -e MYSQL_ROOT_PASSWORD=Lab44Root \
    -e LANG=C.UTF-8 \
    -p 127.0.0.1:3306:3306 \
    -v mysql44-data:/var/lib/mysql \
    mysql:8.4.6 \
    --performance-schema=OFF --innodb-buffer-pool-size=64M
  echo "--- 等待就绪（探测成功后再隔 5 秒复检一次，躲过初始化实例的关闭窗口）---"
  for i in $(seq 1 90); do
    if probe; then
      sleep 5
      if probe; then echo "ready after probe #$i (recheck passed)"; break; fi
      echo "probe #$i ok but recheck failed (init instance shutting down), keep waiting"
    fi
    sleep 2
  done
  docker ps --format '{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}'
  echo "--- docker logs 最后 5 行 ---"
  docker logs mysql44 2>&1 | tail -5
  echo "--- 首次连接 ---"
  docker exec mysql44 mysql -uroot -pLab44Root --table -e "SELECT VERSION(); SHOW DATABASES;" 2>&1
} > raw/01-install.txt 2>&1
echo "raw/01-install.txt redone"

echo "== 步骤 1（重做）：建库建表与增删改查 =="
SQLFILE sql/01-basics.sql > raw/02-basics.txt 2>&1
echo "raw/02-basics.txt redone"

echo "== 步骤 2（重做）：主键冲突 =="
{
  docker exec mysql44 mysql -uroot -pLab44Root --table \
    -e "INSERT INTO shop.users (id, name, phone) VALUES (1, 'Again', '13800000009');" 2>&1 || true
} > raw/03-duplicate-key.txt
echo "raw/03-duplicate-key.txt redone"

echo "== 步骤 3（重做）：应用账号 + 宿主机客户端验证 =="
{
  docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table 2>&1' < sql/02-appuser.sql
  docker run --rm --network host mysql:8.4.6 \
    mysql -h127.0.0.1 -P3306 -ulab -pLab44mysql -e "SELECT CURRENT_USER();"
} > raw/04-appuser.txt 2>&1
echo "raw/04-appuser.txt redone"

echo "== 步骤 4（重做）：GORM 演示 =="
{
  (
    cd /root/lab44/gorm-demo || exit 1
    cat go.mod
    /opt/go1.27.1/bin/go run .
  )
} > raw/05-gorm.txt 2>&1
echo "raw/05-gorm.txt redone"

echo "== 步骤 5（重做）：灌数据 =="
{
  docker exec mysql44 mysql -uroot -pLab44Root \
    -e "TRUNCATE shop.users; TRUNCATE shop.orders; SELECT 'truncated';" 2>&1 || true
  (
    cd /root/lab44/seed || exit 1
    /opt/go1.27.1/bin/go run .
  )
} > raw/06-seed.txt 2>&1
echo "raw/06-seed.txt redone"

echo "== 步骤 6（重做）：EXPLAIN =="
SQLFILE sql/03-explain.sql > raw/07-explain.txt 2>&1
echo "raw/07-explain.txt redone"
echo "== fix done =="
ls -la raw/

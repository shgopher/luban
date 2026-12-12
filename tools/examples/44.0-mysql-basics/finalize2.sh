#!/usr/bin/env bash
# 收尾第 2 版：镜像已修复，不再 pull；数据卷还在——挂回去直接收尾
set -u
cd /root/lab44

echo "== 1. 起容器（挂回幸存的数据卷）+ 就绪探测 =="
{
  docker rm -f mysql44 2>/dev/null || true
  docker run -d --name mysql44 \
    -e MYSQL_ROOT_PASSWORD=Lab44Root \
    -e LANG=C.UTF-8 \
    -p 127.0.0.1:3306:3306 \
    -v mysql44-data:/var/lib/mysql \
    mysql:8.4.6 \
    --performance-schema=OFF --innodb-buffer-pool-size=64M
  echo "--- 等待就绪（探测成功后 5 秒复检，躲过初始化窗口）---"
  probe() { docker exec mysql44 mysql -uroot -pLab44Root -e "SELECT 1" >/dev/null 2>&1; }
  for i in $(seq 1 90); do
    if probe; then
      sleep 5
      if probe; then echo "ready after probe #$i (recheck passed)"; break; fi
    fi
    sleep 2
  done
  docker ps --format '{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}'
  docker exec mysql44 mysql -uroot -pLab44Root --table -e "SELECT VERSION();" 2>&1
} > raw/01-install.txt 2>&1
echo "01: $(wc -c < raw/01-install.txt)B"

echo "== 2. 验证数据还在 =="
docker exec mysql44 mysql -uroot -pLab44Root --table \
  -e "SELECT COUNT(*) AS orders FROM shop.orders; SELECT COUNT(*) AS users FROM shop.users;" 2>&1

echo "== 3. 删索引，重跑 07 =="
mysql -h127.0.0.1 -P3306 -uroot -pLab44Root \
  -e "DROP INDEX idx_orders_user_id ON shop.orders" 2>&1 || true
docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table -v 2>&1' \
  < sql/03-explain.sql > raw/07-explain.txt 2>&1
echo "07: $(wc -c < raw/07-explain.txt)B, ALL hits: $(grep -c '| ALL ' raw/07-explain.txt)"

echo "== 4. 重跑 09 =="
( cd fail && bash fail.sh ) > raw/09-fail.txt 2>&1
echo "09: $(wc -c < raw/09-fail.txt)B, 1040 hits: $(grep -c 1040 raw/09-fail.txt)"
echo "== finalize2 done =="

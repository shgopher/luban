#!/usr/bin/env bash
# 一键跑通分库分表示例：起 MySQL + Proxy → 建表 → 经 Proxy 写 4 行 → 查路由日志。
# 前置：docker compose (v2)、curl；MySQL JDBC 驱动放 ../ext-lib/mysql-connector-j-8.0.33.jar。
# 说明：脚本只在示例网络 luban4414-net 内创建容器；按项目约定，不自动删除任何容器/数据。
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"

# 0 驱动（Proxy 不带 MySQL JDBC）
mkdir -p ../ext-lib
if [ ! -f ../ext-lib/mysql-connector-j-8.0.33.jar ]; then
  curl -sSL -o ../ext-lib/mysql-connector-j-8.0.33.jar \
    https://repo1.maven.org/maven2/com/mysql/mysql-connector-j/8.0.33/mysql-connector-j-8.0.33.jar
fi
mkdir -p conf && cp server.yaml database-sharding.yaml conf/

# 1 起容器
docker compose -f docker-compose.yaml up -d
for i in $(seq 1 40); do
  docker exec luban4414-mysql mysqladmin ping -uroot -proot4414 >/dev/null 2>&1 && break
  sleep 1
done
# 等 MySQL 完成初始化（临时 server 阶段 ping 会假成功）
for i in $(seq 1 40); do
  docker exec luban4414-mysql mysql -uroot -proot4414 -e "SELECT 1" >/dev/null 2>&1 && break
  sleep 1
done
docker exec -i luban4414-mysql mysql -uroot -proot4414 < setup.sql

for i in $(seq 1 45); do
  docker logs luban4414-proxy 2>&1 | grep -q "started successfully" && break
  sleep 1
done

# 2 经 Proxy 写 4 行并查逻辑表
docker run --rm --network luban4414-net mysql:8.0.46 \
  mysql -hluban4414-proxy -P3307 -uroot -proot4414 -e "
    USE sharding_db;
    INSERT INTO t_order VALUES (1,101,1,10.00,'INIT',NOW());
    INSERT INTO t_order VALUES (2,102,2,20.00,'INIT',NOW());
    INSERT INTO t_order VALUES (3,103,3,30.00,'INIT',NOW());
    INSERT INTO t_order VALUES (4,104,4,40.00,'INIT',NOW());
    SELECT order_id,user_id,amount FROM t_order ORDER BY order_id;
  "

# 3 看路由日志（Logic SQL → Actual SQL）
echo "=== 路由日志 ==="
docker logs luban4414-proxy 2>&1 | grep -E "Logic SQL|Actual SQL" | tail -12

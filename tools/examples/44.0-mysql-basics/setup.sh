#!/usr/bin/env bash
# 44.0 实验环境：单容器 MySQL 8.4.6，只监听本机回环地址。
# 用法：在有 Docker 的 Linux 机器上 bash setup.sh
# 这台实验机只有 2 GB 内存还跑着别的组件，所以关掉 performance_schema、
# 把 buffer pool 压到 64M；生产机器不需要这两个参数。
set -euo pipefail

docker pull mysql:8.4.6

docker run -d --name mysql44 \
  -e MYSQL_ROOT_PASSWORD=Lab44Root \
  -e LANG=C.UTF-8 \
  -p 127.0.0.1:3306:3306 \
  -v mysql44-data:/var/lib/mysql \
  mysql:8.4.6 \
  --performance-schema=OFF --innodb-buffer-pool-size=64M

# 等首次初始化完成：第一次启动要建系统库，约 15-30 秒
echo "waiting for mysqld to accept connections..."
until docker exec mysql44 mysql -uroot -pLab44Root -e "SELECT 1" >/dev/null 2>&1; do
  sleep 2
done

docker exec mysql44 mysql -uroot -pLab44Root -e "SELECT VERSION();"

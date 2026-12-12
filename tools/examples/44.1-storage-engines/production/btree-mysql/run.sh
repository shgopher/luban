#!/usr/bin/env bash
# 生产版 B+ 树：真实 MySQL 8.0.46 InnoDB。前置：Docker。
set -e
docker rm -f luban441-mysql 2>/dev/null || true
docker run -d --name luban441-mysql \
  -e MYSQL_ROOT_PASSWORD=luban441pwd -e MYSQL_DATABASE=engine441 \
  -p 13307:3306 mysql:8.0.46 >/dev/null
for i in $(seq 1 40); do
  docker exec luban441-mysql mysqladmin -uroot -pluban441pwd ping >/dev/null 2>&1 && break
  sleep 2
done
docker exec -i luban441-mysql mysql -uroot -pluban441pwd --table \
  < "$(dirname "$0")/setup.sql" 2>/dev/null | tee ../../raw/mysql-btree-full.txt
echo "--- 环境 ---"
docker exec luban441-mysql mysql -uroot -pluban441pwd -N -e "SELECT VERSION();" 2>/dev/null

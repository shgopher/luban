#!/usr/bin/env bash
# 44.0 三条失败路径，每条都带真实报错。跑法：bash fail.sh > raw/09-fail.txt 2>&1
# 故意不清掉错误输出：报错原文就是这一节要存档的东西。
# 客户端装在宿主机上：apt-get install -y mysql-client-core-8.0
ROOTC() { mysql -h127.0.0.1 -P3306 -uroot -pLab44Root "$@"; }

echo '############ 路径一：服务没起，连接被拒绝 ############'
docker stop mysql44
echo '--- 容器停了，docker exec 直接进不去：'
docker exec mysql44 mysql -uroot -pLab44Root -e "SELECT 1" || true
echo '--- 从宿主机连 127.0.0.1:3306：'
ROOTC -e "SELECT 1" || true
docker start mysql44
echo '--- 等 mysqld 就绪再继续（就绪探测）---'
until ROOTC -e "SELECT 1" >/dev/null 2>&1; do sleep 2; done

echo '############ 路径二：密码错，被拒之门外 ############'
ROOTC -pwrong-pass -e "SELECT 1" || true

echo '############ 路径三：连接数被占满，Too many connections ############'
# 把 max_connections 压到 1：用一个分离的后台连接占住唯一的名额
docker exec -d mysql44 mysql -uroot -pLab44Root -e "SET GLOBAL max_connections=1; SELECT SLEEP(15);"
sleep 2
echo '--- 应用账号 lab 连进来（没有管理豁免名额）：'
mysql -h127.0.0.1 -P3306 -ulab -pLab44mysql -e "SELECT 1" || true
echo '--- root 还能进（CONNECTION_ADMIN 有一个豁免名额）：'
ROOTC -e "SELECT 1" || true
echo '--- 等占位连接退出（SLEEP 15 秒），恢复 max_connections：'
sleep 15
ROOTC -e "SET GLOBAL max_connections=151; SELECT @@max_connections;"

#!/bin/bash
# 远程 Ubuntu 24.04.1 上启动一主一备 mysql:8.0.46。只创建，不删除任何远程对象。
# 用法：MYSQL4429_PW='你的测试密码' bash remote-start.sh
set -u
NET=luban4429-net
PW="${MYSQL4429_PW:?set MYSQL4429_PW}"
COMMON="--innodb-buffer-pool-size=32M --performance-schema=OFF --max-connections=40 --default-time-zone=+00:00 --binlog-format=ROW --log-bin=binlog --log-replica-updates=ON --sync-binlog=0 --innodb_flush_log_at_trx_commit=2"

docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET"
docker run -d --name luban4429-master --network "$NET" -p 33329:3306 \
  -e "MYSQL_ROOT_PASSWORD=$PW" mysql:8.0.46 $COMMON --server-id=44291
docker run -d --name luban4429-slave --network "$NET" \
  -e "MYSQL_ROOT_PASSWORD=$PW" mysql:8.0.46 $COMMON --server-id=44292 --relay-log=relaylog --skip-replica-start

for i in $(seq 1 90); do
  M=$(docker exec luban4429-master mysqladmin -uroot -p"$PW" ping 2>/dev/null | tail -1)
  S=$(docker exec luban4429-slave mysqladmin -uroot -p"$PW" ping 2>/dev/null | tail -1)
  if [ "$M" = "mysqld is alive" ] && [ "$S" = "mysqld is alive" ]; then
    echo "BOTH_ALIVE after ${i}s"
    break
  fi
  sleep 2
done

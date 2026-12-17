#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
IMAGE=docker.m.daocloud.io/library/mysql:8.0.46
PASS='LubanPass123!'
docker network create mgr-net >/dev/null 2>&1 || true
for i in 1 2 3; do
  docker rm -f mgr$i >/dev/null 2>&1 || true
  docker volume rm mgr$i-data >/dev/null 2>&1 || true
  docker run -d --name mgr$i --hostname mgr$i --network mgr-net --network-alias mgr$i \
    -e MYSQL_ROOT_PASSWORD="$PASS" -e MYSQL_DATABASE=shop \
    -p 127.0.0.1:1331$i:3306 -v mgr$i-data:/var/lib/mysql "$IMAGE" \
    --server-id=$i --gtid-mode=ON --enforce-gtid-consistency=ON \
    --log-bin=mysql-bin --binlog-format=ROW --binlog-checksum=NONE \
    --log-replica-updates=ON --relay-log=relay-bin \
    --innodb-buffer-pool-size=128M \
    --binlog-expire-logs-seconds=604800 >/dev/null
done
for i in 1 2 3; do
  for t in $(seq 1 90); do
    if docker exec -e MYSQL_PWD="$PASS" mgr$i mysql -uroot -N -e "SELECT 1" >/dev/null 2>&1; then
      echo "mgr$i ready (${t}s)"; break
    fi
    sleep 1
  done
done

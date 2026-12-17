#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
IMAGE=docker.m.daocloud.io/library/mysql:8.0.46
PASS='LubanPass123!'
docker rm -f mysql-bk >/dev/null 2>&1 || true
docker volume rm mysql-bk-data >/dev/null 2>&1 || true
docker run -d --name mysql-bk -e MYSQL_ROOT_PASSWORD="$PASS" -e MYSQL_DATABASE=shop \
  -p 127.0.0.1:13306:3306 -v mysql-bk-data:/var/lib/mysql "$IMAGE" \
  --server-id=1 --log-bin=mysql-bin --binlog-format=ROW --binlog-row-image=FULL \
  --gtid-mode=ON --enforce-gtid-consistency=ON >/dev/null
for t in $(seq 1 90); do
  if docker exec -e MYSQL_PWD="$PASS" mysql-bk mysql -uroot -N -e "SELECT 1" >/dev/null 2>&1; then
    echo "mysql-bk ready (${t}s)"; exit 0
  fi
  sleep 1
done
echo 'mysql-bk failed to become ready' >&2; exit 1

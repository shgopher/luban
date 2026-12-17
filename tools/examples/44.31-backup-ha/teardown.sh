#!/usr/bin/env bash
set -uo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f mysql-bk >/dev/null 2>&1 || true
docker volume rm mysql-bk-data >/dev/null 2>&1 || true
for i in 1 2 3; do
  docker rm -f mgr$i >/dev/null 2>&1 || true
  docker volume rm mgr$i-data >/dev/null 2>&1 || true
done
docker network rm mgr-net >/dev/null 2>&1 || true
rm -f /tmp/mysql-bin.* /tmp/pitr_pos.txt /tmp/pitr_stop.txt
echo 'mysql-bk、mgr1-3、数据卷与网络已清理'

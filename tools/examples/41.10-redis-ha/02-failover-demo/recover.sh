#!/bin/bash
# 故障切换之后：把「旧主库」重新拉起来，让它作为从库挂到新主库下面。
# 这一步是生产上真实会发生的事（进程被拉起 / 机器重启后自动加回集群），
# 也是「拒写保护」解锁的条件：新主库要重新有从库 ack，才肯接受写。
set -euo pipefail

NEW=$(redis-cli -p 26379 sentinel get-master-addr-by-name mymaster | sed -n '2p' | tr -d '"')
NEW_PORT=${NEW:-6411}
echo "当前哨兵认定的主库：127.0.0.1:${NEW_PORT}"

# 旧主库 6410 以从库身份回来；min-replicas-* 照样设上——它随时可能再次被选为主库
redis-server --port 6410 --dir /tmp/redis-ha-demo/6410 \
  --replicaof 127.0.0.1 "$NEW_PORT" \
  --min-replicas-to-write 1 --min-replicas-max-lag 10 \
  --save '' --daemonize yes

for i in $(seq 1 50); do
  redis-cli -p "$NEW_PORT" info replication 2>/dev/null | grep -q "state=online" && break
  sleep 0.2
done
sleep 0.5
echo "--- 新主库的从库列表 ---"
redis-cli -p "$NEW_PORT" info replication | grep -E "^role|connected_slaves|^slave"

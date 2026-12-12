#!/bin/bash
# 起「主从 + 哨兵」最小高可用环境（对应 41.10 生产版一节）
# 用法：./setup.sh   （先跑 teardown.sh 清场）
set -euo pipefail

BASE=/tmp/redis-ha-demo
rm -rf "$BASE"
mkdir -p "$BASE/6410" "$BASE/6411" "$BASE/26379"

# ① 主库 6410：AOF everysec + 防脑裂拒写（1 个从库在线才收写）
redis-server --port 6410 --dir "$BASE/6410" \
  --appendonly yes --appendfsync everysec --aof-use-rdb-preamble yes \
  --repl-backlog-size 64mb \
  --min-replicas-to-write 1 --min-replicas-max-lag 10 \
  --save '' --daemonize yes

# ② 从库 6411：异步复制主库。
#    min-replicas-* 也要设在它身上：哨兵切换后它会成为新主，拒写参数在「当主」时才生效
redis-server --port 6411 --dir "$BASE/6411" \
  --replicaof 127.0.0.1 6410 --save '' --daemonize yes \
  --min-replicas-to-write 1 --min-replicas-max-lag 10

# ③ 哨兵 26379：盯 6410，2 秒无响应判主观下线
#    演示只有 1 个哨兵，quorum 只能配 1；生产要 3 个哨兵、quorum 2
cat > "$BASE/26379/sentinel.conf" <<'EOF'
port 26379
sentinel monitor mymaster 127.0.0.1 6410 1
sentinel down-after-milliseconds mymaster 2000
sentinel failover-timeout mymaster 10000
EOF
redis-server "$BASE/26379/sentinel.conf" --sentinel --daemonize yes

sleep 1
# 等到从库真的 online 再返回：主库设了 min-replicas-to-write 1，
# 从库还没 ack 时客户端连写会直接被拒（NOREPLICAS），那是环境没就绪，不是故障
for i in $(seq 1 50); do
  redis-cli -p 6410 info replication 2>/dev/null | grep -q "state=online" && break
  sleep 0.2
done
sleep 0.5
echo "--- 主从状态 ---"
redis-cli -p 6410 info replication 2>/dev/null | grep -E "^role|connected_slaves"
echo "--- 哨兵盯的主库 ---"
redis-cli -p 26379 sentinel get-master-addr-by-name mymaster

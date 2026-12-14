#!/bin/bash
# 19.7 生产版实验：Redis Cluster 7.4.1 在线再平衡与回滚（全部在新建的 luban197-* 容器里）
set -u
NET=luban197-net
N1=luban197-redis-7100
N2=luban197-redis-7101
N3=luban197-redis-7102
N4=luban197-redis-7103

echo "===== 0. 环境 ====="
docker --version
docker image inspect redis:7.4.1 --format 'redis image id={{.Id}}'

echo "===== 1. 建三主集群 ====="
docker network create "$NET" >/dev/null 2>&1 || true
for p in 7100 7101 7102; do
  name="luban197-redis-$p"
  docker run -d --name "$name" --network "$NET" -p "$p:$p" redis:7.4.1 \
    redis-server --port "$p" --cluster-enabled yes --cluster-config-file nodes.conf \
    --cluster-node-timeout 5000 --appendonly yes
done
docker exec "$N1" redis-cli -p 7100 --cluster create \
  "$N1:7100" "$N2:7101" "$N3:7102" --cluster-replicas 0 --cluster-yes

echo "===== 2. 灌 3000 个 key，看迁移前分布 ====="
seq 0 2999 | awk '{printf "SET user:%d v%d\n", $1, $1}' > /tmp/luban197-set.txt
docker exec -i "$N1" redis-cli -c -p 7100 < /tmp/luban197-set.txt > /dev/null
for p in 7100 7101 7102; do
  echo "before node-$p dbsize=$(docker exec luban197-redis-$p redis-cli -p $p dbsize)"
done
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7101@|7102@' | awk '{print $1, $2, $3, $9}'

echo "===== 3. 加入第 4 个节点 ====="
docker run -d --name "$N4" --network "$NET" -p 7103:7103 redis:7.4.1 \
  redis-server --port 7103 --cluster-enabled yes --cluster-config-file nodes.conf \
  --cluster-node-timeout 5000 --appendonly yes
docker exec "$N1" redis-cli -p 7100 --cluster add-node "$N4:7103" "$N1:7100"

ID7100=$(docker exec "$N1" redis-cli -p 7100 cluster nodes | awk '$2 ~ /:7100@/ {print $1}')
ID7103=$(docker exec "$N1" redis-cli -p 7100 cluster nodes | awk '$2 ~ /:7103@/ {print $1}')
echo "id7100=$ID7100 id7103=$ID7103"

echo "===== 4. 在线迁移：从 7100 搬 2000 个槽到 7103 ====="
docker exec "$N1" redis-cli -p 7100 --cluster reshard "$N1:7100" \
  --cluster-from "$ID7100" --cluster-to "$ID7103" --cluster-slots 2000 --cluster-yes
for p in 7100 7101 7102 7103; do
  echo "after node-$p dbsize=$(docker exec luban197-redis-$p redis-cli -p $p dbsize)"
done
echo '迁移后槽分配（cluster nodes 前四列）:'
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7101@|7102@|7103@' | awk '{print $1, $2, $3, $9}'

echo "===== 5. 失败路径 A：旧节点直接读已迁走的 key -> MOVED ====="
MOVED_N=""
for n in $(seq 0 120); do
  s=$(docker exec "$N1" redis-cli -p 7100 cluster keyslot "user:$n")
  if [ "$s" -lt 2000 ]; then MOVED_N=$n; MOVED_SLOT=$s; break; fi
done
echo "迁移走的样例 key=user:$MOVED_N slot=$MOVED_SLOT"
echo "旧节点 7100 直接 GET:"
docker exec "$N1" redis-cli -p 7100 GET "user:$MOVED_N"
echo "带 -c 的客户端跟随重定向:"
docker exec "$N1" redis-cli -c -p 7100 GET "user:$MOVED_N"

echo "===== 6. 失败路径 B：多 key 命令跨槽 -> CROSSSLOT ====="
docker exec "$N1" redis-cli -c -p 7100 MSET user:100 a user:200 b

echo "===== 7. 失败路径 C：槽处于 MIGRATING 时读旧节点 -> ASK，ASKING 后读新节点成功 ====="
ASK_N=""
for n in $(seq 0 120); do
  s=$(docker exec "$N1" redis-cli -p 7100 cluster keyslot "user:$n")
  if [ "$s" -gt 3000 ] && [ "$s" -lt 5000 ]; then ASK_N=$n; ASK_SLOT=$s; break; fi
done
echo "样例 key=user:$ASK_N slot=$ASK_SLOT"
docker exec "$N1" redis-cli -p 7100 CLUSTER SETSLOT "$ASK_SLOT" MIGRATING "$ID7103"
docker exec "$N4" redis-cli -p 7103 CLUSTER SETSLOT "$ASK_SLOT" IMPORTING "$ID7100"
echo "旧节点 7100 直接 GET:"
docker exec "$N1" redis-cli -p 7100 GET "user:$ASK_N"
echo "客户端 ASKING 后在新节点 7103 GET:"
printf 'ASKING\nGET user:%s\n' "$ASK_N" | docker exec -i "$N4" redis-cli -p 7103
echo "清理迁移标记并核对 owner:"
docker exec "$N1" redis-cli -p 7100 CLUSTER SETSLOT "$ASK_SLOT" NODE "$ID7100"
docker exec "$N4" redis-cli -p 7103 CLUSTER SETSLOT "$ASK_SLOT" NODE "$ID7100"
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7103@' | awk '{print $1, $2, $3, $9}'

echo "===== 8. 回滚：把 2000 个槽搬回 7100 ====="
docker exec "$N1" redis-cli -p 7103 --cluster reshard "$N4:7103" \
  --cluster-from "$ID7103" --cluster-to "$ID7100" --cluster-slots 2000 --cluster-yes
for p in 7100 7101 7102 7103; do
  echo "rollback node-$p dbsize=$(docker exec luban197-redis-$p redis-cli -p $p dbsize)"
done
echo '回滚后槽分配:'
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7103@' | awk '{print $1, $2, $3, $9}'
echo "===== DONE ====="

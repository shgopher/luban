#!/bin/bash
# 19.7 生产版实验（续）：Redis Cluster 7.4.1 在线迁移 2000 槽、三种失败路径、回滚。
set -u
N1=luban197-redis-7100
N4=luban197-redis-7103
ID7100=4561f6f8182432a61e6efe268fa17765d57f85f5
ID7103=6fc9465eaded2af4e179cbe56abf7038a07adf14

echo "===== A. 迁移前 ====="
for p in 7100 7101 7102 7103; do
  echo "before node-$p dbsize=$(docker exec luban197-redis-$p redis-cli -p $p dbsize)"
done
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7103@' | awk '{print $1, $2, $3, $9}'

echo "===== B. 在线迁移：从 7100 搬 2000 个槽到 7103 ====="
docker exec "$N1" redis-cli -p 7100 --cluster reshard "$N1:7100" \
  --cluster-from "$ID7100" --cluster-to "$ID7103" --cluster-slots 2000 --cluster-yes \
  | grep -E 'Moving slot [0-9]+ from luban|Moving slot [0-9]+ from [0-9]|MIGRATING|IMPORTING|\[OK\]|slots:|Ready to move' | tail -25
echo '迁移结果：'
for p in 7100 7101 7102 7103; do
  echo "after node-$p dbsize=$(docker exec luban197-redis-$p redis-cli -p $p dbsize)"
done
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7101@|7102@|7103@' | awk '{print $1, $2, $3, $9}'

echo "===== C. 失败路径 A：旧节点直接读已迁走的 key -> MOVED ====="
MOVED_N=""
for n in $(seq 0 200); do
  s=$(docker exec "$N1" redis-cli -p 7100 cluster keyslot "user:$n")
  if [ "$s" -lt 2002 ]; then MOVED_N=$n; MOVED_SLOT=$s; break; fi
done
echo "样例 key=user:$MOVED_N slot=$MOVED_SLOT"
echo '旧节点 7100 直接 GET（不带 -c）:'
docker exec "$N1" redis-cli -p 7100 GET "user:$MOVED_N"
echo '带 -c 的客户端跟随 MOVED 重定向:'
docker exec "$N1" redis-cli -c -p 7100 GET "user:$MOVED_N"

echo "===== D. 失败路径 B：多 key 命令跨槽 -> CROSSSLOT ====="
docker exec "$N1" redis-cli -c -p 7100 MSET user:100 a user:200 b

echo "===== E. 失败路径 C：槽 MIGRATING 时旧节点读一个尚未搬走的 key -> ASK ====="
ASK_N=""
for n in $(seq 3001 3300); do
  s=$(docker exec "$N1" redis-cli -p 7100 cluster keyslot "user:$n")
  if [ "$s" -gt 3000 ] && [ "$s" -lt 5000 ]; then ASK_N=$n; ASK_SLOT=$s; break; fi
done
echo "样例 key=user:$ASK_N slot=$ASK_SLOT exists=$(docker exec "$N1" redis-cli -p 7100 EXISTS "user:$ASK_N")"
docker exec "$N1" redis-cli -p 7100 CLUSTER SETSLOT "$ASK_SLOT" MIGRATING "$ID7103"
docker exec "$N4" redis-cli -p 7103 CLUSTER SETSLOT "$ASK_SLOT" IMPORTING "$ID7100"
echo '旧节点 7100 直接 GET:'
docker exec "$N1" redis-cli -p 7100 GET "user:$ASK_N"
echo '客户端按 ASK 提示先 ASKING 再在新节点 7103 GET:'
printf 'ASKING\nGET user:%s\n' "$ASK_N" | docker exec -i "$N4" redis-cli -p 7103
echo '清理迁移标记（STABLE）:'
docker exec "$N1" redis-cli -p 7100 CLUSTER SETSLOT "$ASK_SLOT" STABLE
docker exec "$N4" redis-cli -p 7103 CLUSTER SETSLOT "$ASK_SLOT" STABLE
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7103@' | awk '{print $1, $2, $3, $9}'

echo "===== F. 回滚：2002 个槽搬回 7100 ====="
docker exec "$N1" redis-cli -p 7103 --cluster reshard "$N4:7103" \
  --cluster-from "$ID7103" --cluster-to "$ID7100" --cluster-slots 2002 --cluster-yes \
  | grep -E 'Moving slot [0-9]+ from luban|\[OK\]|Ready to move' | tail -12
echo '回滚结果：'
for p in 7100 7101 7102 7103; do
  echo "rollback node-$p dbsize=$(docker exec luban197-redis-$p redis-cli -p $p dbsize)"
done
docker exec "$N1" redis-cli -p 7100 cluster nodes | grep -E '7100@|7103@' | awk '{print $1, $2, $3, $9}'
echo '抽样读回滚后的 key:'
docker exec "$N1" redis-cli -c -p 7100 GET "user:$MOVED_N"
echo "===== DONE ====="

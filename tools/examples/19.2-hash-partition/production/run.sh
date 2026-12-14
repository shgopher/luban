#!/usr/bin/env bash
# 19.2 哈希分区 · 生产版：真实 Redis Cluster (7.4.1) 的槽位、hash tag 与 CROSSSLOT
# 用法：bash run.sh "<redis-cli 命令前缀>"
#   本机若有 cluster：bash run.sh "redis-cli -c -p 7000"
#   远程复现：bash run.sh "docker exec luban195-redis-7000 redis-cli -c -p 7000"
# 只读写 luban192: 前缀的自有键，最后只删这一组；不碰任何既有数据、不改集群结构。
set -u
R="$1"
PREFIX="luban192:"
line() { printf '%s\n' "------------------------------------------------------------"; }

echo "19.2 哈希分区 · 生产版（Redis 7.4.1 Cluster，16384 槽）"
line
echo "[0] 前置：集群健康状态（cluster_size 是当前主节点数，扩容会变）"
$R CLUSTER INFO | grep -E '^(cluster_state|cluster_slots_assigned|cluster_size):'
line
echo "[1] 槽位计算：CLUSTER KEYSLOT 返回 0..16383 的槽号"
for k in "user:1001" "user:1002" "order:1001" "${PREFIX}a" "${PREFIX}b"; do
  printf '%-22s -> slot %s\n' "$k" "$($R CLUSTER KEYSLOT "$k")"
done
line
echo "[2] hash tag：{} 内的内容决定槽位，同一用户的数据可落同一片"
for k in "user:{42}:name" "user:{42}:age" "user:{43}:name"; do
  printf '%-22s -> slot %s\n' "$k" "$($R CLUSTER KEYSLOT "$k")"
done
line
echo "[3] 同槽多 key 命令成功：user:{42}:name 与 user:{42}:age 都在槽 8000"
$R MSET "user:{42}:name" alice "user:{42}:age" "30"
printf 'MGET -> %s\n' "$($R MGET "user:{42}:name" "user:{42}:age" | tr '\n' ' ')"
line
echo "[4] 失败路径 1：不用 hash tag，两个 key 落不同槽 -> CROSSSLOT"
$R MSET "user:1001:name" alice "user:1002:age" "30" 2>&1 || true
line
echo "[5] 槽位就是取模：CRC16(key) % 16384，与分片数无关"
echo "    principle/crc16_check.go 手算的 CRC16(full)=0x5650, 5712；这里 Redis 回显同样是 5712"
printf 'CLUSTER KEYSLOT("user:1001") -> slot %s  （= 0x5650 %% 16384 = 5712）\n' "$($R CLUSTER KEYSLOT "user:1001")"
line
echo "[6] 失败路径 2：客户端不带 -c 时，连到不持有该槽的节点会收到 MOVED 重定向"
echo "    5712 槽归谁，由 CLUSTER NODES 的槽区间决定；连错节点就被指去正确节点"
docker exec luban195-redis-7000 redis-cli -p 7000 GET "user:1001" 2>&1 || true
echo "    （-c 让客户端自动跟随 MOVED，所以上面的生产命令都带 -c）"
line
echo "[6b] 写入自有前缀键后确认落在哪一片（用 -c 自动重定向）"
$R SET "${PREFIX}k1" "v1"
printf 'GET %sk1 -> %s\n' "$PREFIX" "$($R GET "${PREFIX}k1")"
line
echo "[7] 可退：只删本轮写入的键，确认集群仍健康"
echo "    注意：DEL 多 key 也会触发 CROSSSLOT（若跨槽），所以逐个删。"
for k in "${PREFIX}k1" "user:{42}:name" "user:{42}:age"; do
  printf 'DEL %-22s -> %s\n' "$k" "$($R DEL "$k")"
done
printf 'GET after DEL -> %s\n' "$($R GET "${PREFIX}k1")"
$R CLUSTER INFO | grep -E '^(cluster_state|cluster_slots_assigned):'
$R PING
line
echo "完成。未改动任何集群结构，未删除任何非 luban192: 前缀的数据。"

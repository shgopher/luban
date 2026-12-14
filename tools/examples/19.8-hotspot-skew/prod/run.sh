#!/usr/bin/env bash
# 19.8 生产版：Redis Cluster 7.4.1 上的热 key 与加盐实验（远程 Linux 实跑）
# 前置：Docker、redis:7.4.1 镜像、主机端口 7200/7201/7202 空闲。
# 宿主没有 redis-cli，统一用 docker exec 进容器执行；只创建/读取/写入 luban198-redis-*，不删除任何既有内容。
set -u

NAME=luban198-redis
PORTS="7200 7201 7202"
rcli() { docker exec ${NAME}-7200 redis-cli -p 7200 "$@"; }

echo "## 1. 起 3 主集群（已存在则复用，不删除）"
for p in $PORTS; do
  n="${NAME}-${p}"
  if ! docker ps --format '{{.Names}}' | grep -qx "$n"; then
    if docker ps -a --format '{{.Names}}' | grep -qx "$n"; then
      docker start "$n" >/dev/null
    else
      docker run -d --name "$n" --network host redis:7.4.1 \
        redis-server --port "$p" --cluster-enabled yes \
        --cluster-config-file "nodes-${p}.conf" --cluster-node-timeout 5000 \
        --appendonly no --dir /data >/dev/null
    fi
  fi
  echo "$n $(docker ps --filter name="^${n}$" --format '{{.Status}}')"
done
if ! rcli CLUSTER INFO | tr -d '\r' | grep -q 'cluster_state:ok'; then
  docker exec ${NAME}-7200 redis-cli --cluster create 127.0.0.1:7200 127.0.0.1:7201 127.0.0.1:7202 --cluster-yes | tail -6
fi
rcli CLUSTER INFO | tr -d '\r' | grep -E 'cluster_state|cluster_size|cluster_slots_assigned'
echo "Redis $(docker exec ${NAME}-7200 redis-cli --version | awk '{print $2}')"
echo "槽位范围："
rcli CLUSTER NODES | grep master | awk '{print $2, $NF}'
echo

hits() {
  docker exec ${NAME}-"$1" redis-cli -p "$1" INFO stats | tr -d '\r' | awk -F: '/^keyspace_hits:/{print $2}'
}

echo "## 2. 单热 key：600 次 GET 全落一片"
KEY='hot:product:42'
echo "slot=$(rcli CLUSTER KEYSLOT "$KEY")"
rcli -c SET "$KEY" v42
b0=$(hits 7200); b1=$(hits 7201); b2=$(hits 7202)
for i in $(seq 1 600); do rcli -c GET "$KEY" >/dev/null; done
a0=$(hits 7200); a1=$(hits 7201); a2=$(hits 7202)
echo "keyspace_hits 增量: 7200=$((a0-b0)) 7201=$((a1-b1)) 7202=$((a2-b2))"
echo

echo "## 3. 加盐：16 个桶 hot:{s}:product:42"
for s in $(seq 0 15); do
  k="hot:{${s}}:product:42"
  echo "salt=$((s)) slot=$(rcli CLUSTER KEYSLOT "$k")"
  rcli -c SET "$k" "v${s}" >/dev/null
done
b0=$(hits 7200); b1=$(hits 7201); b2=$(hits 7202)
for i in $(seq 0 599); do
  k="hot:{$((i % 16))}:product:42"
  rcli -c GET "$k" >/dev/null
done
a0=$(hits 7200); a1=$(hits 7201); a2=$(hits 7202)
echo "keyspace_hits 增量: 7200=$((a0-b0)) 7201=$((a1-b1)) 7202=$((a2-b2))"
echo

echo "## 4. 失败路径 A：盐放在 {} 外，槽位不变"
for s in 0 1 2 3; do
  k="hot:{product:42}#${s}"
  echo "$k slot=$(rcli CLUSTER KEYSLOT "$k")"
done
echo

echo "## 5. 失败路径 B：跨槽 MGET"
rcli -c MGET 'hot:{0}:product:42' 'hot:{1}:product:42'
echo

echo "## 6. 失败路径 C：客户端未开集群模式"
rcli GET 'hot:{2}:product:42'
echo

echo "## 7. 可退：盐数调回 1，原 key 仍可读（未删任何键）"
rcli -c GET "$KEY"

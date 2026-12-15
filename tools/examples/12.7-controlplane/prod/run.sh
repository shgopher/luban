#!/usr/bin/env bash
# 生产版：真实 Redis 7.4.1 上的三种控制面形态。只创建 luban127-* 容器，不删除任何既有资源。
set -u

wait_port() {
  for _ in $(seq 1 40); do
    if (echo > "/dev/tcp/127.0.0.1/$1") >/dev/null 2>&1; then return 0; fi
    sleep 0.25
  done
  return 1
}

start_redis() {
  name="$1"; port="$2"
  if docker ps -a --format '{{.Names}}' | grep -qx "$name"; then
    docker start "$name" >/dev/null 2>&1 || true
  else
    docker run -d --name "$name" -p "$port:6379" redis:7.4.1 \
      redis-server --save '' --appendonly no >/dev/null
  fi
  wait_port "$port" || echo "WAIT_TIMEOUT $name"
}

echo '=== 生产版：Redis 7.4.1 上的三种控制面 ==='
go build -o /tmp/luban127-bin . || exit 1
run() { /tmp/luban127-bin "$@"; }

start_redis luban127-central 16379
for i in 1 2 3; do
  start_redis "luban127-shard$i" "$((16379 + i))"
done
echo 'redis ready: central=16379 shard1=16380 shard2=16381 shard3=16382'

echo '--- 路径1：集中式正常（一个 Redis 分配 100 个序号） ---'
run central

echo '--- 路径2：非集中式正常（4 节点各自分配，nodeID 唯一） ---'
run local

echo '--- 路径3：非集中式冲突（两个节点用了同一个 nodeID） ---'
run collision

echo '--- 路径4：混合分片正常（90 个 key 分到 3 个 Redis） ---'
run sharded

echo '--- 失败路径A：停掉集中式 Redis，集中式全灭 ---'
docker stop luban127-central >/dev/null
sleep 1
run central
echo "exit=$?"

echo '--- 失败路径B：停掉一个分片，仅该片失败 ---'
docker stop luban127-shard2 >/dev/null
sleep 1
run sharded

echo '--- 可退：重启 Redis，集中式与分片恢复 ---'
docker start luban127-central >/dev/null
docker start luban127-shard2 >/dev/null
sleep 1
run central
run sharded

#!/usr/bin/env bash
set -euo pipefail

IMAGE="quay.io/coreos/etcd:v3.5.16"
NET="luban2110-quorum-net"
N1="luban2110-etcd1"
N2="luban2110-etcd2"
N3="luban2110-etcd3"
CLI="luban21.10-quorum-cli"

cleanup() {
  docker rm -f "$CLI" >/dev/null 2>&1 || true
}
trap cleanup EXIT

for cmd in docker; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "缺少 $cmd，请先安装 Docker"; exit 1; }
done

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "缺少镜像 $IMAGE，先执行：docker pull --platform linux/amd64 $IMAGE"
  exit 2
fi

if ! docker network inspect "$NET" >/dev/null 2>&1; then
  docker network create "$NET" >/dev/null
fi

for i in 1 2 3; do
  name="luban2110-etcd$i"
  if docker inspect "$name" >/dev/null 2>&1; then
    echo "容器 $name 已存在，跳过创建（脚本不删除任何既有对象）"
  else
    docker run -d --name "$name" --network "$NET" "$IMAGE" etcd \
      --name "etcd$i" --data-dir /etcd-data \
      --listen-client-urls http://0.0.0.0:2379 \
      --advertise-client-urls "http://${name}:2379" \
      --listen-peer-urls http://0.0.0.0:2380 \
      --initial-advertise-peer-urls "http://${name}:2380" \
      --initial-cluster "etcd1=http://luban2110-etcd1:2380,etcd2=http://luban2110-etcd2:2380,etcd3=http://luban2110-etcd3:2380" \
      --initial-cluster-state new --initial-cluster-token luban2110-cluster \
      --heartbeat-interval 100 --election-timeout 1000 --pre-vote=true >/dev/null
  fi
done

echo "等待三节点集群就绪..."
for i in $(seq 1 30); do
  if docker exec "$N1" etcdctl --endpoints="http://$N1:2379,http://$N2:2379,http://$N3:2379" endpoint health --cluster >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

status() {
  docker exec "$N1" etcdctl --endpoints="http://luban2110-etcd1:2379,http://luban2110-etcd2:2379,http://luban2110-etcd3:2379" endpoint status --cluster -w table 2>/dev/null || true
}

echo "=== 场景1：三节点稳态，恰好一个 leader ==="
status | grep -E '\|' | awk -F'|' '{gsub(/ /,"",$2); gsub(/ /,"",$6); print $2, "IS LEADER=" $6}'

echo "=== 场景2：停掉两个节点，只剩 1/3（少数派），写入应失败 ==="
docker stop "$N2" >/dev/null
docker stop "$N3" >/dev/null
sleep 2
set +e
out=$(docker run --rm --network luban2110-quorum-net quay.io/coreos/etcd:v3.5.16 etcdctl --endpoints=http://luban2110-etcd1:2379 --command-timeout=3s put /blocked x 2>&1)
code=$?
set -e
printf '%s\n' "$out" | head -3
echo "写入退出码=$code"

echo "=== 场景3：可退路径——重启另外两台，旧键可读，新键可写（只读核对后用独占键）==="
docker start "$N2" >/dev/null
docker start "$N3" >/dev/null
sleep 5
docker run --rm --network luban2110-quorum-net quay.io/coreos/etcd:v3.5.16 etcdctl --endpoints="http://luban2110-etcd1:2379" get /health-check >/dev/null || true
status | head -5
docker run --rm --network luban2110-quorum-net quay.io/coreos/etcd:v3.5.16 etcdctl --endpoints="http://luban2110-etcd1:2379" put /health-check ok
docker run --rm --network luban2110-quorum-net quay.io/coreos/etcd:v3.5.16 etcdctl --endpoints="http://luban2110-etcd1:2379" get /health-check
echo "提示：本脚本不清理容器与网络；如确认保留数据，可用 podman/docker rm -f 与 network rm 自行清理"

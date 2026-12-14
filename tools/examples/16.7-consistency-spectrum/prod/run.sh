#!/usr/bin/env bash
# 16.7 生产版：etcd 3.5.16 三节点，孤立节点上的线性一致读 vs serializable 读
# 只创建容器 / 网络并改演示 key；不执行 docker rm / docker network rm，不删除任何已有内容。
set -u

NET=luban167-net
SUB=172.38.76.0/24
IP1=172.38.76.11
IP2=172.38.76.12
IP3=172.38.76.13
N1=luban167-etcd1
N2=luban167-etcd2
N3=luban167-etcd3
IMAGE=quay.io/coreos/etcd:v3.5.16
CLUSTER=etcd1=http://${IP1}:2380,etcd2=http://${IP2}:2380,etcd3=http://${IP3}:2380
DIR=$(cd "$(dirname "$0")" && pwd)
cd "$DIR" || exit 1

echo "=== 0 前置：镜像 $IMAGE、Go $(go version | awk '{print $3}') ==="
docker image inspect "$IMAGE" >/dev/null 2>&1 || docker pull "$IMAGE"

docker network inspect "$NET" >/dev/null 2>&1 || docker network create --driver bridge --subnet "$SUB" "$NET"

start_node() {
  local name=$1 ip=$2 peer=$3 clientport=$4 hostport=$5
  if docker container inspect "$name" >/dev/null 2>&1; then
    echo "容器 $name 已存在，复用"
    return
  fi
  local pub=""
  if [ -n "$hostport" ]; then
    pub="-p ${hostport}:${clientport}"
  fi
  # shellcheck disable=SC2086
  docker run -d --name "$name" --network "$NET" --ip "$ip" $pub "$IMAGE" \
    etcd --name "$peer" \
    --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 \
    --advertise-client-urls http://${ip}:2379 \
    --listen-peer-urls http://0.0.0.0:2380 \
    --initial-advertise-peer-urls http://${ip}:2380 \
    --initial-cluster "$CLUSTER" \
    --initial-cluster-token luban167-cluster \
    --initial-cluster-state new \
    --heartbeat-interval 100 --election-timeout 1000 >/dev/null
  echo "已创建容器 $name ($ip)"
}

start_node "$N1" "$IP1" etcd1 2379 12379
start_node "$N2" "$IP2" etcd2 2379 22379
start_node "$N3" "$IP3" etcd3 2379 ""
sleep 5

echo "=== 1 三节点健康（quorum = 2） ==="
docker exec "$N1" etcdctl --endpoints=http://127.0.0.1:2379 endpoint health
docker exec "$N1" etcdctl --endpoints=http://127.0.0.1:2379 member list -w table | sed -n '1,5p'

CGO_ENABLED=0 GO111MODULE=on go build -o ./etcd-client main.go
docker cp ./etcd-client "$N1":/tmp/etcd-client >/dev/null
docker cp ./etcd-client "$N2":/tmp/etcd-client >/dev/null

# 容器内的客户端走节点本地 2379；断开网络后端口映射会消失，但容器内回路仍然可用
call_in() {
  local container=$1 mode=$2 key=$3 val=${4-}
  printf '$ docker exec -e ETCD_ENDPOINT=http://127.0.0.1:2379 -e MODE=%s -e KEY=%s -e VAL=%s %s /tmp/etcd-client\n' "$mode" "$key" "$val" "$container"
  docker exec -e ETCD_ENDPOINT=http://127.0.0.1:2379 -e MODE="$mode" -e KEY="$key" -e VAL="$val" "$container" /tmp/etcd-client
}

echo "=== 2 基线：多数派写 CREATED，两种读都拿到 CREATED ==="
call_in "$N2" put order:7 CREATED
call_in "$N2" lget order:7
call_in "$N2" sget order:7

echo "=== 3 只把 etcd1 断开：etcd2 + etcd3 仍是多数派 ==="
docker network disconnect "$NET" "$N1"
sleep 4

echo "=== 4 多数派写 PAID ==="
call_in "$N2" put order:7 PAID
call_in "$N2" lget order:7

echo "=== 5 孤立节点：线性一致读要拿 quorum，3 秒后超时 ==="
call_in "$N1" lget order:7

echo "=== 5b 孤立节点：写同样要拿 quorum，写失败 ==="
call_in "$N1" put order:7 CANCEL-shanghai

echo "=== 6 孤立节点：serializable 读只读本地，返回旧值 CREATED ==="
call_in "$N1" sget order:7

echo "=== 7 可退：把 etcd1 接回网络，追平后再做线性一致读 ==="
docker network connect --ip "$IP1" "$NET" "$N1"
sleep 6
call_in "$N1" lget order:7

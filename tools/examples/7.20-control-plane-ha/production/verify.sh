#!/bin/sh
# 7.20 生产版：在三成员 etcd 上拔掉一台、再拔掉一台，观察 quorum。
# 用法：sh production/verify.sh
# 依赖：Docker；镜像 quay.io/coreos/etcd:v3.5.17；网段 172.30.0.0/24 未被占用。
set -eu

NET=luban720-net
EP=http://172.30.0.11:2379,http://172.30.0.12:2379,http://172.30.0.13:2379
C="docker exec luban720-etcd1 etcdctl --endpoints=$EP --dial-timeout=2s --command-timeout=6s"

cleanup() {
  for c in luban720-etcd1 luban720-etcd2 luban720-etcd3; do
    docker rm -f "$c" >/dev/null 2>&1 || true
  done
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT

cleanup
docker network create --subnet 172.30.0.0/24 "$NET" >/dev/null
for i in 1 2 3; do
  ip=$((10 + i))
  docker run -d --name "luban720-etcd$i" --hostname "etcd$i" --network "$NET" --ip "172.30.0.$ip" \
    quay.io/coreos/etcd:v3.5.17 etcd \
    --name "etcd$i" --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls "http://etcd$i:2379" \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls "http://etcd$i:2380" \
    --initial-cluster etcd1=http://etcd1:2380,etcd2=http://etcd2:2380,etcd3=http://etcd3:2380 \
    --initial-cluster-state new --initial-cluster-token luban720 >/dev/null
done
sleep 5

echo "=== member list (3 alive)"
$C member list -w table
echo "=== put v1"
$C put /demo/key v1
echo "=== stop etcd3 (1 down)"
docker stop luban720-etcd3 >/dev/null
$C put /demo/key v2 || true
$C endpoint health || true
$C get /demo/key || true
echo "=== stop etcd2 (2 down)"
docker stop luban720-etcd2 >/dev/null
$C put /demo/key v3 || echo "EXIT=$?"
$C get /demo/key || echo "EXIT=$?"
$C endpoint health || echo "EXIT=$?"
echo "=== start etcd3 (2 alive)"
docker start luban720-etcd3 >/dev/null
sleep 4
$C put /demo/key v4 || true
$C get /demo/key || true
echo "=== start etcd2 (3 alive)"
docker start luban720-etcd2 >/dev/null
sleep 4
$C endpoint health || true
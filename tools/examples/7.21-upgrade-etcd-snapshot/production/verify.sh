#!/bin/sh
# 7.21 生产版：kind 集群 kubeadm 升级演练 + etcd 快照/恢复演练。
# 用法：sh production/verify.sh
# 依赖：Docker、kind v0.24.0、kubectl v1.31.0、kindest/node:v1.31.0、quay.io/coreos/etcd:v3.5.17。
# 会新建 kind 集群 luban721 与 etcd 容器 luban721-etcd，结束时清理。
set -eu

NAME=luban721
ETCD_IMAGE=quay.io/coreos/etcd:v3.5.17
WORK=/opt/luban721
KUBECTL=${KUBECTL:-kubectl}
KIND=${KIND:-kind}

cleanup() {
  "$KIND" delete cluster --name "$NAME" >/dev/null 2>&1 || true
  docker rm -f luban721-etcd luban721-restored >/dev/null 2>&1 || true
  docker network rm luban721-net >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

mkdir -p "$WORK/backup"
"$KIND" create cluster --name "$NAME" --image kindest/node:v1.31.0 --wait 180s

export KUBECONFIG=$HOME/.kube/config
echo "=== kubeadm upgrade plan"
docker exec "$NAME-control-plane" kubeadm upgrade plan 2>&1 | sed -n '1,35p'

echo "=== 替换 kubeadm 到 v1.31.14 并 apply（读者可按实际最新 patch 替换版本号）"
curl -sSL -o "$WORK/kubeadm-new" https://dl.k8s.io/release/v1.31.14/bin/linux/amd64/kubeadm
chmod +x "$WORK/kubeadm-new"
docker cp "$WORK/kubeadm-new" "$NAME-control-plane:/kubeadm-new"
docker exec "$NAME-control-plane" sh -c \
  'kubeadm upgrade apply v1.31.14 --yes' 2>&1 | tail -12

echo "=== 升级后版本与备份"
"$KUBECTL" version 2>&1 | head -4
"$KUBECTL" get nodes -o wide
docker exec "$NAME-control-plane" ls -1 /etc/kubernetes/tmp/

echo "=== kubelet 升级（kind 节点里直接替换二进制）"
curl -sSL -o "$WORK/kubelet-new" https://dl.k8s.io/release/v1.31.14/bin/linux/amd64/kubelet
chmod +x "$WORK/kubelet-new"
docker cp "$WORK/kubelet-new" "$NAME-control-plane:/kubelet-new"
docker exec "$NAME-control-plane" sh -c \
  'systemctl stop kubelet && cp /kubelet-new /usr/bin/kubelet && chmod +x /usr/bin/kubelet && systemctl start kubelet'
sleep 15
"$KUBECTL" get nodes -o wide

echo "=== drain / uncordon"
"$KUBECTL" drain "$NAME-control-plane" --ignore-daemonsets --delete-emptydir-data
"$KUBECTL" get nodes
"$KUBECTL" uncordon "$NAME-control-plane"

echo "=== 真实集群 etcd 快照"
docker exec "$NAME-control-plane" sh -c \
  'CID=$(crictl ps --name etcd --state Running -q | head -1); crictl exec $CID etcdctl --endpoints=https://127.0.0.1:2379 --cacert=/etc/kubernetes/pki/etcd/ca.crt --cert=/etc/kubernetes/pki/etcd/server.crt --key=/etc/kubernetes/pki/etcd/server.key snapshot save /var/lib/etcd/snap.db'
docker cp "$NAME-control-plane:/var/lib/etcd/snap.db" "$WORK/backup/k8s-snap.db"

echo "=== 单成员 etcd：写入 -> 拍快照 -> 再写 -> 恢复"
docker network create --subnet 172.31.0.0/24 luban721-net >/dev/null
docker run -d --name luban721-etcd --hostname etcd1 --network luban721-net --ip 172.31.0.11 \
  -v "$WORK/backup":/backup "$ETCD_IMAGE" etcd --name etcd1 --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://etcd1:2379 \
  --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://etcd1:2380 \
  --initial-cluster etcd1=http://etcd1:2380 >/dev/null
sleep 4
E="docker exec luban721-etcd etcdctl --endpoints=http://172.31.0.11:2379"
$E put /demo/key v4
$E snapshot save /backup/snap.db
$E put /demo/key after-snapshot
$E put /demo/newkey 新增
docker run --rm -v "$WORK/backup":/backup "$ETCD_IMAGE" etcdctl snapshot status /backup/snap.db -w table
docker run --rm -v "$WORK/backup":/backup "$ETCD_IMAGE" etcdctl snapshot restore /backup/snap.db --data-dir=/backup/restore 2>&1 | tail -1

echo "=== 恢复失败路径：复用非空目录"
docker run --rm -v "$WORK/backup":/backup "$ETCD_IMAGE" etcdctl snapshot restore /backup/snap.db --data-dir=/backup/restore 2>&1 || true

echo "=== 用恢复出的数据起 etcd，读快照里的键"
docker run -d --name luban721-restored --network luban721-net --ip 172.31.0.20 \
  -v "$WORK/backup/restore":/etcd-data "$ETCD_IMAGE" etcd --name etcd-restored --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://172.31.0.20:2379 \
  --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://172.31.0.20:2380 \
  --initial-cluster etcd-restored=http://172.31.0.20:2380 --force-new-cluster >/dev/null
sleep 4
docker exec luban721-restored etcdctl --endpoints=http://172.31.0.20:2379 get /demo/key
docker exec luban721-restored etcdctl --endpoints=http://172.31.0.20:2379 get /demo/newkey
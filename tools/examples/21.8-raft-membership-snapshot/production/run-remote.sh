#!/bin/bash
# 21.8 生产版：etcd 3.5.16 成员变更 + 快照恢复。
# 用法：PREFIX=luban218 bash production/run-remote.sh | tee raw/remote-etcd-$(date +%F).txt
# 只创建自有容器 / 目录 / 网络 / 快照；不删除任何既有对象。重跑请换 PREFIX。
set -u
P=${PREFIX:-luban218}
NET="${P}-net"
IMG="quay.io/coreos/etcd:v3.5.16"
BASE="/root/${P}"
EP3="http://${P}-etcd1:2379,http://${P}-etcd2:2379,http://${P}-etcd3:2379"
EP4="$EP3,http://${P}-etcd4:2379"
EP5="$EP4,http://${P}-etcd5:2379"
EP1="http://${P}-etcd1:2379"

mkdir -p "$BASE"/{snap,restore-a,restore-b}
docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
for i in 1 2 3 4 5; do
  if docker ps -a --format '{{.Names}}' | grep -qx "${P}-etcd${i}"; then
    echo "容器 ${P}-etcd${i} 已存在；为避免覆盖既有对象，请换 PREFIX 重跑"; exit 2
  fi
done

CLUSTER3="${P}-etcd1=http://${P}-etcd1:2380,${P}-etcd2=http://${P}-etcd2:2380,${P}-etcd3=http://${P}-etcd3:2380"
start_node() {
  local i="$1" cluster="$2" state="$3"
  docker run -d --name "${P}-etcd${i}" --network "$NET" "$IMG" etcd \
    --name "${P}-etcd${i}" --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 \
    --advertise-client-urls "http://${P}-etcd${i}:2379" \
    --listen-peer-urls http://0.0.0.0:2380 \
    --initial-advertise-peer-urls "http://${P}-etcd${i}:2380" \
    --initial-cluster "$cluster" --initial-cluster-state "$state" \
    --initial-cluster-token "${P}-token" \
    --heartbeat-interval 100 --election-timeout 1000 >/dev/null
}

echo "=== 环境 ==="
docker version --format 'docker {{.Server.Version}}'
docker run --rm "$IMG" etcd --version | head -2
echo "镜像：$IMG；心跳 100ms；选举超时 1000ms"

for i in 1 2 3; do start_node "$i" "$CLUSTER3" new; done
sleep 5
echo; echo "=== 场景1：三节点起步 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP3" member list -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP3" put order/218 paid-99
docker exec "${P}-etcd1" etcdctl --endpoints="$EP3" get order/218

echo; echo "=== 场景2：一次加一个，先加第 4 个 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP3" member add "${P}-etcd4" --peer-urls="http://${P}-etcd4:2380"
start_node 4 "$CLUSTER3,${P}-etcd4=http://${P}-etcd4:2380" existing
sleep 5
docker exec "${P}-etcd1" etcdctl --endpoints="$EP4" member list -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP4" endpoint health -w table

echo; echo "=== 失败路径1：没等健康就加第 5 个，被集群拒绝 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP4" --command-timeout=2s member add "${P}-etcd5" --peer-urls="http://${P}-etcd5:2380" 2>&1
echo "退出码=$?"
echo "-- 可退：等健康后重试 --"
docker exec "${P}-etcd1" etcdctl --endpoints="$EP4" member add "${P}-etcd5" --peer-urls="http://${P}-etcd5:2380"
CLUSTER5="$CLUSTER3,${P}-etcd4=http://${P}-etcd4:2380,${P}-etcd5=http://${P}-etcd5:2380"
start_node 5 "$CLUSTER5" existing
sleep 5
docker exec "${P}-etcd1" etcdctl --endpoints="$EP5" member list -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP5" endpoint health -w table

echo; echo "=== 失败路径2：重复 peer URL 被拒绝 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP5" member add "${P}-etcd6" --peer-urls="http://${P}-etcd4:2380" 2>&1
echo "退出码=$?"

echo; echo "=== 场景3：拍快照，记录 revision / raft index ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP5" put order/218 paid-99
docker exec "${P}-etcd1" etcdctl --endpoints="$EP1" endpoint status -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP1" snapshot save /etcd-data/snap.db 2>&1 | tail -3
docker cp "${P}-etcd1:/etcd-data/snap.db" "$BASE/snap.db" >/dev/null
docker run --rm --network "$NET" --entrypoint etcdutl \
  -v "$BASE/snap.db:/snap/snap.db:ro" "$IMG" snapshot status /snap/snap.db -w table

echo; echo "=== 场景4：快照后写 188，恢复到新目录 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP5" put order/218 paid-188
docker exec "${P}-etcd1" etcdctl --endpoints="$EP5" get order/218
mkdir -p "$BASE/restore-a/node1"
docker run --rm --network "$NET" --entrypoint etcdctl \
  -v "$BASE/snap.db:/snap/snap.db:ro" -v "$BASE/restore-a:/restore" "$IMG" \
  snapshot restore /snap/snap.db --data-dir /restore/node1 \
  --name "${P}-restored" --initial-cluster "${P}-restored=http://${P}-restored:2380" \
  --initial-advertise-peer-urls "http://${P}-restored:2380" \
  --initial-cluster-token "${P}-restore-token" 2>&1 | tail -3
docker run -d --name "${P}-restored" --network "$NET" \
  -v "$BASE/restore-a/node1:/etcd-data" "$IMG" etcd \
  --name "${P}-restored" --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 \
  --advertise-client-urls "http://${P}-restored:2379" \
  --listen-peer-urls http://0.0.0.0:2380 \
  --initial-advertise-peer-urls "http://${P}-restored:2380" \
  --initial-cluster "${P}-restored=http://${P}-restored:2380" \
  --initial-cluster-state new --initial-cluster-token "${P}-restore-token" \
  --heartbeat-interval 100 --election-timeout 1000 >/dev/null
sleep 5
echo "-- 恢复节点读到快照里的 99；主集群保持 188 --"
docker exec "${P}-restored" etcdctl --endpoints="http://${P}-restored:2379" get order/218
docker exec "${P}-restored" etcdctl --endpoints="http://${P}-restored:2379" endpoint status -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP1" get order/218

echo; echo "=== 失败路径3：恢复到已有目录被拒，换空目录可退 ==="
docker run --rm --network "$NET" --entrypoint etcdctl \
  -v "$BASE/snap.db:/snap/snap.db:ro" -v "$BASE/restore-a:/restore" "$IMG" \
  snapshot restore /snap/snap.db --data-dir /restore/node1 \
  --name "${P}-retry" --initial-cluster "${P}-retry=http://${P}-retry:2380" \
  --initial-advertise-peer-urls "http://${P}-retry:2380" \
  --initial-cluster-token "${P}-retry-token" 2>&1
echo "退出码=$?"
mkdir -p "$BASE/restore-b/node1"
docker run --rm --network "$NET" --entrypoint etcdctl \
  -v "$BASE/snap.db:/snap/snap.db:ro" -v "$BASE/restore-b:/restore" "$IMG" \
  snapshot restore /snap/snap.db --data-dir /restore/node1 \
  --name "${P}-retry" --initial-cluster "${P}-retry=http://${P}-retry:2380" \
  --initial-advertise-peer-urls "http://${P}-retry:2380" \
  --initial-cluster-token "${P}-retry-token" 2>&1 | tail -3
echo "退出码=${PIPESTATUS[0]}"

echo; echo "=== 完成：容器仍保留，未删除任何既有对象 ==="
docker ps -a --format '{{.Names}} {{.Status}}' | grep "^${P}-" | sort

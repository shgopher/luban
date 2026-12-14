#!/bin/bash
# 21.5 生产版：真实 etcd 3.5.16 三节点集群的选主证据。
# 本机：bash run.sh | tee ../raw/local-production.txt
# 远程：ssh root@HOST 'bash -s' < run.sh | tee ../raw/remote-production.txt
# 只在自有网络/容器里操作；不删除任何既有对象。
set -u
P=${PREFIX:-luban215}
NET="${P}-net"
NETPV="${P}-net-pv"
EP="http://${P}-etcd1:2379,http://${P}-etcd2:2379,http://${P}-etcd3:2379"
EPV="http://${P}-pv-etcd1:2379,http://${P}-pv-etcd2:2379,http://${P}-pv-etcd3:2379"
IMG="quay.io/coreos/etcd:v3.5.16"

launch() {
  local prefix="$1" net="$2" prevote="$3"
  docker network create "$net" >/dev/null 2>&1 || true
  local cluster=""
  for i in 1 2 3; do
    [ -n "$cluster" ] && cluster="$cluster,"
    cluster="${cluster}etcd${i}=http://${prefix}-etcd${i}:2380"
  done
  for i in 1 2 3; do
    docker run -d --name "${prefix}-etcd${i}" --network "$net" "$IMG" etcd \
      --name "etcd${i}" --data-dir /etcd-data \
      --listen-client-urls http://0.0.0.0:2379 \
      --advertise-client-urls "http://${prefix}-etcd${i}:2379" \
      --listen-peer-urls http://0.0.0.0:2380 \
      --initial-advertise-peer-urls "http://${prefix}-etcd${i}:2380" \
      --initial-cluster "$cluster" --initial-cluster-state new \
      --initial-cluster-token "${prefix}-cluster" \
      --heartbeat-interval 100 --election-timeout 1000 --pre-vote="$prevote" >/dev/null
  done
}

echo "=== 环境 ==="
docker version --format 'docker {{.Server.Version}}'
docker run --rm "$IMG" etcd --version | head -2
echo "镜像：${IMG}；心跳 100ms；选举超时 1000ms"

launch "$P" "$NET" true
launch "${P}-pv" "$NETPV" false
sleep 5

echo; echo "=== 场景1：三节点稳态，key 写入与线性一致读 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" put order/7 paid-99
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" get order/7

echo; echo "=== 场景2：kill 当前 leader，观察切主与 term 变化 ==="
leader=$(docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table | awk -F'|' '$6 ~ /true/ {gsub(/ /,"",$2); sub("http://","",$2); sub(":2379","",$2); print $2}')
echo "原 leader：$leader"
t0=$(python3 -c 'import time;print(time.time())')
docker stop "$leader" >/dev/null
out=""
for i in $(seq 1 40); do
  out=$(docker exec "${P}-etcd2" etcdctl --endpoints="http://${P}-etcd2:2379,http://${P}-etcd3:2379" --command-timeout=1s endpoint status --cluster -w table 2>/dev/null)
  newleader=$(printf '%s' "$out" | awk -F'|' '$6 ~ /true/ {gsub(/ /,"",$2); sub("http://","",$2); sub(":2379","",$2); print $2}')
  [ -n "$newleader" ] && break
  sleep 0.2
done
t1=$(python3 -c 'import time;print(time.time())')
python3 -c "print('轮询间隔 0.2s，检测到新 leader 用时 %.2fs' % ($t1-$t0))"
echo "新 leader：$newleader"
printf '%s\n' "$out"
docker exec "${P}-etcd2" etcdctl --endpoints="http://${P}-etcd2:2379,http://${P}-etcd3:2379" get order/7
docker start "$leader" >/dev/null
sleep 3

echo; echo "=== 场景3：多数派丢失，写入失败，恢复后可写（可退路径）==="
docker stop "${P}-etcd2" >/dev/null
docker stop "${P}-etcd3" >/dev/null
sleep 2
docker exec "${P}-etcd1" etcdctl --endpoints="http://${P}-etcd1:2379" --command-timeout=2s endpoint status -w table 2>&1
echo "-- 写入预期失败 --"
docker exec "${P}-etcd1" etcdctl --endpoints="http://${P}-etcd1:2379" --command-timeout=1s put order/8 should-fail 2>&1
echo "退出码=$?"
docker start "${P}-etcd2" >/dev/null
docker start "${P}-etcd3" >/dev/null
sleep 3
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" get order/7
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" put order/8 recovered

echo; echo "=== 场景4：PreVote=true，隔离节点 6s 后回归，健康 leader 不被打断 ==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table | grep -E "${P}-etcd1|${P}-etcd3"
docker network disconnect "$NET" "${P}-etcd3"
sleep 6
echo "-- 被隔离节点自己看到的 term（只查 127.0.0.1）--"
docker exec "${P}-etcd3" etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=2s endpoint status -w table 2>&1
docker network connect "$NET" "${P}-etcd3"
sleep 4
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table

echo; echo "=== 场景5：PreVote=false 对照，隔离节点 term 膨胀并抢主 ==="
docker exec "${P}-pv-etcd1" etcdctl --endpoints="$EPV" endpoint status --cluster -w table
docker network disconnect "$NETPV" "${P}-pv-etcd3"
sleep 6
echo "-- 被隔离节点自己看到的 term --"
docker exec "${P}-pv-etcd3" etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=2s endpoint status -w table 2>&1
docker network connect "$NETPV" "${P}-pv-etcd3"
sleep 4
docker exec "${P}-pv-etcd1" etcdctl --endpoints="$EPV" endpoint status --cluster -w table

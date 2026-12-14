#!/bin/bash
# 21.7 生产版：真实 etcd 3.5.16 三节点集群，观察安全性四条性质在真实组件里的样子。
# 本机：PREFIX=luban217l bash production/run.sh | tee raw/local-production.txt
# 远程：ssh root@HOST 'PREFIX=luban217r bash -s' < production/run.sh | tee raw/remote-production.txt
# 只在自有网络/容器里操作；不删除任何既有对象；口令不落盘。
set -u
P=${PREFIX:-luban217}
NET="${P}-net"
EP="http://${P}-etcd1:2379,http://${P}-etcd2:2379,http://${P}-etcd3:2379"
IMG="quay.io/coreos/etcd:v3.5.16"

# 取当前 leader 的容器名（在 etcd1 上查全集群）
leader_of() {
  docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table 2>/dev/null \
    | awk -F'|' '$6 ~ /true/ {gsub(/ /,"",$2); sub("http://","",$2); sub(":2379","",$2); print $2}'
}

launch() {
  docker network create "$NET" >/dev/null 2>&1 || true
  local cluster=""
  for i in 1 2 3; do
    [ -n "$cluster" ] && cluster="$cluster,"
    cluster="${cluster}etcd${i}=http://${P}-etcd${i}:2380"
  done
  for i in 1 2 3; do
    docker run -d --name "${P}-etcd${i}" --network "$NET" "$IMG" etcd \
      --name "etcd${i}" --data-dir /etcd-data \
      --listen-client-urls http://0.0.0.0:2379 \
      --advertise-client-urls "http://${P}-etcd${i}:2379" \
      --listen-peer-urls http://0.0.0.0:2380 \
      --initial-advertise-peer-urls "http://${P}-etcd${i}:2380" \
      --initial-cluster "$cluster" --initial-cluster-state new \
      --initial-cluster-token "${P}-cluster" \
      --heartbeat-interval 100 --election-timeout 1000 >/dev/null
  done
}

echo "=== 环境 ==="
docker version --format 'docker {{.Server.Version}}'
docker run --rm "$IMG" etcd --version | head -2
echo "镜像：${IMG}；心跳 100ms；选举超时 1000ms"

launch
sleep 5

echo; echo "=== 场景1：三节点稳态，写一条已提交条目，线性一致读（状态机安全）==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" put order/7 paid-99
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" get order/7

echo; echo "=== 场景2：kill 当前 leader，已提交条目出现在新 leader（leader 完整性）==="
leader=$(leader_of)
echo "原 leader：$leader"
docker stop "$leader" >/dev/null
# 从一个存活节点查，避免查被停掉的那个
if [ "$leader" = "${P}-etcd1" ]; then q="${P}-etcd2"; else q="${P}-etcd1"; fi
surv="http://${P}-etcd2:2379,http://${P}-etcd3:2379"
newleader=""
for i in $(seq 1 40); do
  newleader=$(docker exec "$q" etcdctl --endpoints="$surv" --command-timeout=1s endpoint status --cluster -w table 2>/dev/null \
    | awk -F'|' '$6 ~ /true/ {gsub(/ /,"",$2); sub("http://","",$2); sub(":2379","",$2); print $2}')
  [ -n "$newleader" ] && break
  sleep 0.2
done
echo "新 leader：$newleader"
docker exec "$q" etcdctl --endpoints="$surv" endpoint status --cluster -w table
echo "-- 从新 leader 读已提交的 order/7 --"
docker exec "$newleader" etcdctl --endpoints="http://${newleader}:2379" get order/7
docker start "$leader" >/dev/null
sleep 3

echo; echo "=== 场景3：三节点 raft term 与 index 收敛一致（日志匹配的结果）==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table

echo; echo "=== 场景4：多数派丢失，少数派拒绝写入（相交保证），恢复后可写（可退路径）==="
docker stop "${P}-etcd2" >/dev/null
docker stop "${P}-etcd3" >/dev/null
sleep 2
docker exec "${P}-etcd1" etcdctl --endpoints="http://${P}-etcd1:2379" --command-timeout=2s endpoint status -w table 2>&1
echo "-- 写入预期失败 --"
docker exec "${P}-etcd1" etcdctl --endpoints="http://${P}-etcd1:2379" --command-timeout=1s put order/8 should-fail 2>&1 | tail -2
echo "退出码=${PIPESTATUS[0]}"
echo "-- 恢复多数派 --"
docker start "${P}-etcd2" >/dev/null
docker start "${P}-etcd3" >/dev/null
sleep 4
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" put order/8 recovered
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" get order/7

echo; echo "=== 场景5：隔离节点回归，日志对齐（日志匹配的修复）==="
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table
docker network disconnect "$NET" "${P}-etcd3"
sleep 2
docker exec "${P}-etcd1" etcdctl --endpoints="http://${P}-etcd1:2379,http://${P}-etcd2:2379" put order/9 while-isolated
sleep 4
echo "-- 隔离期间：健康两节点的 index（已推进）--"
docker exec "${P}-etcd1" etcdctl --endpoints="http://${P}-etcd1:2379,http://${P}-etcd2:2379" endpoint status --cluster -w table 2>&1
echo "-- 被隔离节点自己的状态（index 落后，且 no leader）--"
docker exec "${P}-etcd3" etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=2s endpoint status -w table 2>&1
docker network connect "$NET" "${P}-etcd3"
sleep 4
echo "-- 回归后：三节点 index 与 term 对齐 --"
docker exec "${P}-etcd1" etcdctl --endpoints="$EP" endpoint status --cluster -w table
echo "-- 回归节点读到隔离期写入的 order/9 --"
docker exec "${P}-etcd3" etcdctl --endpoints="$EP" get order/9

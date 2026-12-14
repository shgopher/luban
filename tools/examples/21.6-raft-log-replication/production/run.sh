#!/bin/bash
# 21.6 生产版：真实 etcd 3.5.16 三节点集群，观察日志复制、落后补齐、多数派提交与失败恢复。
# 只创建自有名字的网络与容器；不删除、不清理任何既有对象。可重复执行（同名容器存在即复用）。
set -u
IMAGE=quay.io/coreos/etcd:v3.5.16
NET=luban216-net
N1=luban216-etcd1
N2=luban216-etcd2
N3=luban216-etcd3
NAMES="$N1 $N2 $N3"
CLUSTER="$N1=http://$N1:2380,$N2=http://$N2:2380,$N3=http://$N3:2380"

echo "=== 环境：etcd 3.5.16（${IMAGE}），三节点 ${NET}，心跳 100ms / 选举超时 1000ms ==="

if ! docker network inspect "$NET" >/dev/null 2>&1; then
  docker network create "$NET" >/dev/null
fi
for n in $NAMES; do
  if ! docker ps -a --format '{{.Names}}' | grep -qx "$n"; then
    docker run -d --name "$n" --network "$NET" "$IMAGE" etcd \
      --name "$n" --data-dir /etcd-data \
      --listen-client-urls http://0.0.0.0:2379 \
      --advertise-client-urls http://$n:2379 \
      --listen-peer-urls http://0.0.0.0:2380 \
      --initial-advertise-peer-urls http://$n:2380 \
      --initial-cluster "$CLUSTER" \
      --initial-cluster-state new --initial-cluster-token luban216-cluster \
      --heartbeat-interval 100 --election-timeout 1000 >/dev/null
  fi
done

alive() { docker exec "$1" etcdctl --endpoints="http://$1:2379" endpoint status >/dev/null 2>&1; }
field() { printf '%s' "$1" | grep -o '"'"$2"'":[0-9]*' | head -1 | cut -d: -f2; }
idx_of() { field "$(docker exec "$1" etcdctl --endpoints="http://$1:2379" endpoint status -w json 2>/dev/null)" raftIndex; }
wait_up() {
  local n try ok
  for try in $(seq 1 80); do
    ok=0
    for n in $NAMES; do if alive "$n"; then ok=$((ok+1)); fi; done
    if [ "$ok" -eq 3 ]; then return 0; fi
    sleep 0.5
  done
  echo "  集群未就绪"; return 1
}
wait_node() {
  local n="$1" try
  for try in $(seq 1 80); do if alive "$n"; then return 0; fi; sleep 0.5; done
  echo "  $n 未就绪"; return 1
}
status_snapshot() {
  local n out mid lead term idx is_leader
  for n in $NAMES; do
    if ! alive "$n"; then printf '  %s offline\n' "$n"; continue; fi
    out=$(docker exec "$n" etcdctl --endpoints="http://$n:2379" endpoint status -w json 2>/dev/null)
    mid=$(field "$out" member_id)
    lead=$(field "$out" leader)
    term=$(field "$out" raftTerm)
    idx=$(field "$out" raftIndex)
    if [ "$mid" = "$lead" ]; then is_leader=true; else is_leader=false; fi
    printf '  %s leader=%s term=%s index=%s\n' "$n" "$is_leader" "$term" "$idx"
  done
}
put_key() { docker exec "$N1" etcdctl --endpoints="http://$N1:2379" put "$1" "$2" 2>&1; }
get_key() { docker exec "$1" etcdctl --endpoints="http://$1:2379" get "$2" 2>/dev/null; }

wait_up || exit 1

echo
echo "=== 场景1：三节点稳态，写后读 ==="
status_snapshot
echo "  put order/42=paid-99 → $(put_key order/42 paid-99)"
echo "  get order/42 → $(get_key "$N1" order/42 | tail -1)"

echo
echo "=== 场景2：停掉一台 follower，多数派仍可提交；落后节点重启后补齐 ==="
docker stop "$N3" >/dev/null
echo "  docker stop ${N3}（少一台，仍有 2/3）"
echo "  put order/43=paid-100 → $(put_key order/43 paid-100)"
echo "  put order/44=paid-101 → $(docker exec "$N1" etcdctl --endpoints="http://$N1:2379" put order/44 paid-101 2>&1)"
status_snapshot
docker start "$N3" >/dev/null
for try in $(seq 1 80); do
  alive "$N3" || { sleep 0.5; continue; }
  i3=$(idx_of "$N3"); i1=$(idx_of "$N1")
  if [ -n "$i3" ] && [ -n "$i1" ] && [ "$i3" -ge "$i1" ]; then break; fi
  sleep 0.5
done
echo "  重启 $N3 后：index etcd3=$i3 / etcd1=$i1"
echo "  从重启节点读回：order/42=$(docker exec "$N3" etcdctl --endpoints="http://$N3:2379" get order/42 2>/dev/null | tail -1) order/43=$(docker exec "$N3" etcdctl --endpoints="http://$N3:2379" get order/43 2>/dev/null | tail -1)"

echo
echo "=== 场景3：只剩 1/3 节点，写入失败 ==="
docker stop "$N2" >/dev/null
docker stop "$N3" >/dev/null
err=$(docker exec "$N1" etcdctl --endpoints="http://$N1:2379" --command-timeout=1s put order/45 blocked 2>&1)
rc=$?
echo "  写入退出码=$rc"
printf '%s\n' "$err" | grep -o 'context deadline exceeded' | tail -1 | sed 's/^/  客户端报错：/'

echo
echo "=== 场景4：重启另外两台（可退路径），写入恢复 ==="
docker start "$N2" >/dev/null
docker start "$N3" >/dev/null
for try in $(seq 1 80); do
  ok=0
  for n in $NAMES; do if alive "$n"; then ok=$((ok+1)); fi; done
  if [ "$ok" -eq 3 ]; then break; fi
  sleep 0.5
done
status_snapshot
printf '  get order/44 → %s\n' "$(docker exec "$N1" etcdctl --endpoints="http://$N1:2379" get order/44 2>/dev/null | tail -1)"
printf '  put order/45=recovered → %s\n' "$(docker exec "$N1" etcdctl --endpoints="http://$N1:2379" put order/45 recovered 2>&1)"
printf '  get order/45 → %s\n' "$(docker exec "$N1" etcdctl --endpoints="http://$N1:2379" get order/45 2>/dev/null | tail -1)"

echo "=== 场景5：只读核对（dry-run，不写任何键）==="
status_snapshot
printf '  get order/42 → %s（未写）\n' "$(docker exec "$N1" etcdctl --endpoints="http://$N1:2379" get order/42 2>/dev/null | tail -1)"

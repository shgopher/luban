#!/bin/bash
# 21.12 生产版：真实 etcd 3.5.16 三节点集群，把正文的对比账落到真组件上：
#   ① 读路径：线性一致读（默认）vs 串行读（--consistency=s）
#   ② 多数派：停一台 follower 仍可写；只剩 1/3 写失败（报错 + 退出码）
#   ③ 批量杠杆：60 次独立读往返 vs 1 次 get --prefix 读回 60 键
#   ④ 可退：重启节点集群恢复、写入重新可用；末段只读核对不写任何键
# 只创建自有名字的网络与容器；不删除、不清理任何既有对象。同名容器存在即复用。
set -u
IMAGE=quay.io/coreos/etcd:v3.5.16
NET=luban2112-net
N1=luban2112-etcd1
N2=luban2112-etcd2
N3=luban2112-etcd3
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
      --initial-cluster-state new --initial-cluster-token luban2112-cluster \
      --heartbeat-interval 100 --election-timeout 1000 >/dev/null
  fi
done

alive() { docker exec "$1" etcdctl --endpoints="http://$1:2379" endpoint status >/dev/null 2>&1; }
field() { printf '%s' "$1" | grep -o '"'"$2"'":[0-9]*' | head -1 | cut -d: -f2; }
leader_of() {
  local n out mid lead
  for n in $NAMES; do
    alive "$n" || continue
    out=$(docker exec "$n" etcdctl --endpoints="http://$n:2379" endpoint status -w json 2>/dev/null)
    mid=$(field "$out" member_id); lead=$(field "$out" leader)
    if [ "$mid" = "$lead" ]; then echo "$n"; return 0; fi
  done
  echo ""
}
wait_quorum() {
  local try ok
  for try in $(seq 1 80); do
    ok=0
    for n in $NAMES; do if alive "$n"; then ok=$((ok+1)); fi; done
    if [ "$ok" -ge 2 ] && [ -n "$(leader_of)" ]; then return 0; fi
    sleep 0.5
  done
  echo "  集群未形成多数派"; return 1
}
wait_all() {
  local try ok
  for try in $(seq 1 80); do
    ok=0
    for n in $NAMES; do if alive "$n"; then ok=$((ok+1)); fi; done
    if [ "$ok" -eq 3 ]; then return 0; fi
    sleep 0.5
  done
  return 1
}
put() { docker exec "$1" etcdctl --endpoints="http://$1:2379" put "$2" "$3" 2>&1; }
get_lin() { docker exec "$1" etcdctl --endpoints="http://$1:2379" get "$2" 2>/dev/null | tail -1; }
get_serial() { docker exec "$1" etcdctl --endpoints="http://$1:2379" --consistency=s get "$2" 2>/dev/null | tail -1; }
# 找一台当前存活、且不是 leader 的 follower
pick_follower() {
  local L="$1" n
  for n in $NAMES; do if [ "$n" != "$L" ] && alive "$n"; then echo "$n"; return 0; fi; done
  echo ""
}

wait_all || exit 1
L=$(leader_of)
F=$(pick_follower "$L")
echo "  当前 leader=${L}，follower=${F}"

echo
echo "=== 场景1：稳态，写后读（两种读路径都读到刚写的值）==="
echo "  put order/100=paid-A → $(put "$L" order/100 paid-A)"
echo "  线性一致读(get 默认)   on ${L} → $(get_lin "$L" order/100)"
echo "  线性一致读(get 默认)   on ${F} → $(get_lin "$F" order/100)"
echo "  串行读(--consistency=s) on ${F} → $(get_serial "$F" order/100)"
echo "  说明：稳态无复制延迟时二者一致；差异只在 leader 失联时暴露。"

echo
echo "=== 场景2：leader 失联，选出新 leader，从新 leader 写读仍成功 ==="
docker stop "$L" >/dev/null
echo "  docker stop ${L}（旧 leader 下线）"
for try in $(seq 1 80); do
  NL=$(leader_of)
  if [ -n "$NL" ] && [ "$NL" != "$L" ]; then break; fi
  sleep 0.5
done
echo "  新 leader=${NL}（term 切换，旧主被隔离）"
echo "  put order/101=paid-B on ${NL} → $(put "$NL" order/101 paid-B)"
echo "  线性一致读 order/101 on ${NL} → $(get_lin "$NL" order/101)"
echo "  若此刻还有客户端连着旧主 ${L}：它在旧 state machine 上读到的仍是旧值；"
echo "  线性一致读会先向多数派确认 leader 身份，发现多数派已不认旧主，从而拒绝/转向。"

echo
echo "=== 场景3：多数派提交 —— 停一台 follower（仍有 2/3），写成功 ==="
# 重启旧主，确保三节点齐全，再停一台真正的 follower
docker start "$L" >/dev/null 2>&1
wait_all >/dev/null 2>&1
L2=$(leader_of)
F2=$(pick_follower "$L2")
docker stop "$F2" >/dev/null
echo "  docker stop ${F2}（${L2} 仍是 leader，存活 2/3）"
echo "  put order/102=paid-C → $(put "$L2" order/102 paid-C)"
echo "  读回 order/102 → $(get_lin "$L2" order/102)"

echo
echo "=== 场景4：只剩 1/3 节点，写入失败（客户端报错 + 退出码）==="
L3=$(leader_of)
for n in $NAMES; do if [ "$n" != "$L3" ]; then docker stop "$n" >/dev/null 2>&1; fi; done
err=$(docker exec "$L3" etcdctl --endpoints="http://$L3:2379" --command-timeout=2s put order/103 blocked 2>&1)
rc=$?
echo "  写入退出码=$rc"
printf '%s\n' "$err" | grep -o 'context deadline exceeded' | tail -1 | sed 's/^/  客户端报错：/'

echo
echo "=== 场景5：可退 —— 重启三节点，集群恢复，写入重新可用 ==="
for n in $NAMES; do docker start "$n" >/dev/null 2>&1; done
wait_all >/dev/null 2>&1
L4=$(leader_of)
echo "  集群恢复，leader=${L4}"
echo "  put order/103=recovered → $(put "$L4" order/103 recovered)"
echo "  读回 order/103 → $(get_lin "$L4" order/103)"

echo
echo "=== 场景6：批量杠杆 —— 读回 60 个键，60 次独立往返 vs 1 次 get --prefix ==="
for i in $(seq 1 60); do docker exec "$L4" etcdctl --endpoints="http://$L4:2379" put "bench/r/$i" v >/dev/null 2>&1; done
t0=$(date +%s%N)
for i in $(seq 1 60); do docker exec "$L4" etcdctl --endpoints="http://$L4:2379" get "bench/r/$i" >/dev/null 2>&1; done
t1=$(date +%s%N)
t2=$(date +%s%N)
cnt=$(docker exec "$L4" etcdctl --endpoints="http://$L4:2379" get bench/r/ --prefix --keys-only 2>/dev/null | grep -c '^bench/r/')
t3=$(date +%s%N)
seq_ms=$(( (t1-t0)/1000000 ))
pfx_ms=$(( (t3-t2)/1000000 ))
echo "  60 次独立 get 往返：${seq_ms} ms"
echo "  1 次 get --prefix 读回 ${cnt} 个键：${pfx_ms} ms"
echo "  说明：墙钟随机器/网络浮动，看的是'把 N 次往返压成 1 次'的量级差。"

echo
echo "=== 场景7：只读核对（dry-run，不写任何键）==="
for n in $NAMES; do
  out=$(docker exec "$n" etcdctl --endpoints="http://$n:2379" endpoint status -w json 2>/dev/null)
  mid=$(field "$out" member_id); lead=$(field "$out" leader)
  if [ "$mid" = "$lead" ]; then role=leader; else role=follower; fi
  echo "  $n role=$role term=$(field "$out" raftTerm) index=$(field "$out" raftIndex)"
done
echo "  order/100 → $(get_lin "$(leader_of)" order/100)（未改）"

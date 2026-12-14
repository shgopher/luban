#!/usr/bin/env bash
# 16.2 生产版：etcd 3.5.16 三节点集群，隔离一个 follower 后对照两种一致性读。
# 只新建本脚本命名的网络与容器；不删除任何既有容器 / 镜像 / 卷 / 网络 / 文件。
set -euo pipefail

NET=luban162c-net
E1=luban162c-e1
E2=luban162c-e2
E3=luban162c-e3
IMG=quay.io/coreos/etcd:v3.5.16
CLUSTER="e1=http://luban162c-e1:2380,e2=http://luban162c-e2:2380,e3=http://luban162c-e3:2380"

say() { printf '\n$ %s\n' "$*"; }

start_member() {
  local name=$1 ctr=$2
  docker run -d --name "$ctr" --network "$NET" "$IMG" \
    /usr/local/bin/etcd --name "$name" --data-dir /data \
    --listen-client-urls http://0.0.0.0:2379 \
    --advertise-client-urls "http://${ctr}:2379" \
    --listen-peer-urls http://0.0.0.0:2380 \
    --initial-advertise-peer-urls "http://${ctr}:2380" \
    --initial-cluster "$CLUSTER" \
    --initial-cluster-state new \
    --initial-cluster-token luban162c >/dev/null
}

put() {
  docker exec "$1" /usr/local/bin/etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=3s put price "$2"
}

get() {
  docker exec "$1" /usr/local/bin/etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=3s get price --consistency="$2" || true
}

say "docker network create --subnet 172.39.64.0/24 $NET"
docker network inspect "$NET" >/dev/null 2>&1 || docker network create --subnet 172.39.64.0/24 "$NET" >/dev/null

say "docker run -d --name $E1/$E2/$E3 --network $NET $IMG (etcd 3.5.16)"
start_member e1 "$E1"
start_member e2 "$E2"
start_member e3 "$E3"

say "等待三节点选主完成（etcdctl endpoint health）"
for _ in $(seq 1 60); do
  if docker exec "$E1" /usr/local/bin/etcdctl --endpoints=http://127.0.0.1:2379 endpoint health >/dev/null 2>&1 \
     && docker exec "$E3" /usr/local/bin/etcdctl --endpoints=http://127.0.0.1:2379 endpoint health >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "$E1" /usr/local/bin/etcdctl --endpoints=http://127.0.0.1:2379 endpoint health

say "docker exec $E1 etcdctl put price 42"
put "$E1" 42

say "docker exec $E2 etcdctl get price --consistency=s   # 分区前， follower 已同步"
get "$E2" s

say "docker network disconnect $NET $E2"
docker network disconnect "$NET" "$E2"
sleep 4

say "docker exec $E1 etcdctl put price 43   # e1 + e3 仍是多数派，写入成功"
put "$E1" 43

say "docker exec $E1 etcdctl get price --consistency=l   # 从有 quorum 的节点线性一致读"
get "$E1" l

say "docker exec $E2 etcdctl get price --consistency=s   # 被隔离的 follower：陈旧值"
get "$E2" s

say "docker exec $E2 etcdctl get price --consistency=l   # 同一个 follower：线性一致读失败"
get "$E2" l

say "docker network connect $NET $E2 --alias $E2"
docker network connect "$NET" "$E2" --alias "$E2"

say "等待 e2 追平（只看返回值，不看延迟）"
for _ in $(seq 1 60); do
  v=$(docker exec "$E2" /usr/local/bin/etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=3s get price --consistency=s 2>/dev/null | tail -n 1 || true)
  if [ "$v" = "43" ]; then break; fi
  sleep 1
done

say "docker exec $E2 etcdctl get price --consistency=s   # 恢复后：陈旧读也回到新值"
get "$E2" s

say "docker exec $E2 etcdctl get price --consistency=l   # 恢复后：线性一致读恢复"
get "$E2" l

say "docker exec $E1 etcdctl put price 42   # 回滚：把 key 写回实验前的值"
put "$E1" 42

say "docker exec $E1 etcdctl get price --consistency=l"
get "$E1" l

printf '\n%s\n' '说明：网络已恢复、key 已写回 42；三个容器与网络保留，未删除任何既有资源。'

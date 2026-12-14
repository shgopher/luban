#!/bin/sh
# 生产版：etcd 的少数派拒写（CP 姿态）与 Redis 独立副本照答旧值（AP 姿态）
# 只创建网络与容器，不删除任何镜像、卷、容器、目录或数据；结束保持原状。
set -u

NET=cap171c-net
E1=cap171c-etcd1
E2=cap171c-etcd2
E3=cap171c-etcd3
RM=cap171c-redis-m
RR=cap171c-redis-r
SUB=172.41.171.

say() { printf '\n=== %s ===\n' "$1"; }
EC() { c=$1; shift; docker exec -e ETCDCTL_API=3 "$c" etcdctl "$@"; }
wait_etcd() {
  for n in $(seq 1 30); do
    h=$(EC "$E1" --endpoints=http://${SUB}11:2379 endpoint health --cluster 2>&1)
    case "$h" in *"is healthy"*"is healthy"*"is healthy"*) return 0;; esac
    sleep 1
  done
  return 1
}

say '0 前置：镜像钉死'
docker image inspect quay.io/coreos/etcd:v3.5.16 --format 'etcd {{.Id}}' | cut -c1-20
docker image inspect redis:7.4.1 --format 'redis {{.Id}}' | cut -c1-20

docker network inspect "$NET" >/dev/null 2>&1 || docker network create --subnet ${SUB}0/24 "$NET" >/dev/null
say '1 起三节点 etcd（静态集群，IP 固定）'
for i in 1 2 3; do
  name=cap171c-etcd$i
  ip=${SUB}1$i
  docker inspect "$name" >/dev/null 2>&1 || docker run -d --name "$name" --network "$NET" --ip "$ip" \
    quay.io/coreos/etcd:v3.5.16 etcd \
    --name etcd$i --data-dir /data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://$ip:2379 \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://$ip:2380 \
    --initial-cluster "etcd1=http://${SUB}11:2380,etcd2=http://${SUB}12:2380,etcd3=http://${SUB}13:2380" \
    --initial-cluster-token cap171c --initial-cluster-state new >/dev/null
done

say '2 复位并等三节点健康（脚本可重复跑）'
docker network disconnect -f "$NET" "$E3" 2>/dev/null || true
docker network connect --ip ${SUB}13 "$NET" "$E3" >/dev/null
wait_etcd && echo 'cluster=3/3 healthy' || echo 'cluster=NOT healthy'
EC "$E1" --endpoints=http://${SUB}11:2379 endpoint health --cluster 2>&1

say '3 分区前：写入 balance=100，三节点都读到 100'
EC "$E1" --endpoints=http://${SUB}11:2379 put balance 100 2>&1
for i in 1 2 3; do
  printf 'etcd%d: ' "$i"
  EC "cap171c-etcd$i" --endpoints=http://127.0.0.1:2379 get balance 2>&1 | tr '\n' ' '
  echo
done

say '4 造分区：摘掉 etcd3 的网络（容器还在、进程还活着）'
docker network disconnect -f "$NET" "$E3"
echo "etcd3 networks: $(docker inspect "$E3" --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}} {{end}}')"

say '5 少数派写：etcd3 上 put 失败（CP 姿态：宁可拒答，不返回旧值）'
EC "$E3" --endpoints=http://127.0.0.1:2379 --command-timeout=2s put balance 200 2>&1 || true
say '5b 少数派默认线性一致读也失败；显式 serializable 读能拿到旧值 100'
EC "$E3" --endpoints=http://127.0.0.1:2379 --command-timeout=2s get balance 2>&1 || true
EC "$E3" --endpoints=http://127.0.0.1:2379 --consistency=s get balance 2>&1 || true

say '6 多数派侧（etcd1+etcd2）照常写 200 并读到 200'
EC "$E1" --endpoints=http://${SUB}11:2379 put balance 200 2>&1
for i in 1 2; do
  printf 'etcd%d: ' "$i"
  EC "cap171c-etcd$i" --endpoints=http://127.0.0.1:2379 get balance 2>&1 | tr '\n' ' '
  echo
done

say '7 恢复网络：etcd3 追上 200（可退，不删容器）'
docker network connect --ip ${SUB}13 "$NET" "$E3" >/dev/null
for n in $(seq 1 30); do
  v=$(EC "$E3" --endpoints=http://127.0.0.1:2379 get balance 2>&1)
  case "$v" in *200*) break;; esac
  sleep 1
done
printf 'etcd3: %s\n' "$(echo "$v" | tr '\n' ' ')"

say '8 Redis 主从：分区前从库读到 100'
docker inspect "$RM" >/dev/null 2>&1 || docker run -d --name "$RM" --network "$NET" --ip ${SUB}21 \
  redis:7.4.1 redis-server --appendonly no --save '' >/dev/null
docker inspect "$RR" >/dev/null 2>&1 || docker run -d --name "$RR" --network "$NET" --ip ${SUB}22 \
  redis:7.4.1 redis-server --appendonly no --save '' >/dev/null
docker network disconnect -f "$NET" "$RR" 2>/dev/null || true
docker network connect --ip ${SUB}21 "$NET" "$RM" 2>/dev/null || true
docker network connect --ip ${SUB}22 "$NET" "$RR" >/dev/null
docker exec "$RR" redis-cli replicaof ${SUB}21 6379 >/dev/null
for n in $(seq 1 30); do
  st=$(docker exec "$RR" redis-cli info replication 2>/dev/null | tr -d '\r' | grep -c 'master_link_status:up' || true)
  [ "$st" = 1 ] && break
  sleep 1
done
docker exec "$RM" redis-cli set balance 100 >/dev/null
for n in $(seq 1 30); do
  [ "$(docker exec "$RR" redis-cli get balance)" = 100 ] && break
  sleep 1
done
echo "master: $(docker exec "$RM" redis-cli get balance)"
echo "replica: $(docker exec "$RR" redis-cli get balance)"
echo "$(docker exec "$RM" redis-cli info replication | tr -d '\r' | grep connected_slaves)"

say '9 造分区：从库脱离复制流继续服务，主库写 200，从库照答旧值 100（AP 姿态）'
docker network disconnect -f "$NET" "$RR"
docker exec "$RR" redis-cli replicaof NO ONE
docker exec "$RM" redis-cli set balance 200 >/dev/null
echo "master: $(docker exec "$RM" redis-cli get balance)"
echo "isolated replica: $(docker exec "$RR" redis-cli get balance)"
echo "isolated replica role: $(docker exec "$RR" redis-cli info replication | tr -d '\r' | grep '^role:')"

say '10 恢复：从库重新挂回主库并同步到 200（可退，不删容器）'
docker network connect --ip ${SUB}22 "$NET" "$RR"
docker exec "$RR" redis-cli replicaof ${SUB}21 6379 >/dev/null
for n in $(seq 1 30); do
  v2=$(docker exec "$RR" redis-cli get balance)
  [ "$v2" = 200 ] && break
  sleep 1
done
echo "replica after rejoin: $v2"
echo "replica role: $(docker exec "$RR" redis-cli info replication | tr -d '\r' | grep '^role:')"

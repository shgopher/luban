#!/bin/bash
# 17.3 生产版：etcd 3.5.16 三节点（CP）与 Redis 7.4.1 主从（AP）的分区对照。
# 只创建容器 / 网络并改配置，不执行 docker rm / network rm；重复运行会重置演示 key。
# 若 172.38.73.0/24 与已有网络冲突，改 NET 与 IP1..IPR 后重跑。
set -u
NET=luban173-net
IP1=172.38.73.31 IP2=172.38.73.32 IP3=172.38.73.33
IPM=172.38.73.34 IPR=172.38.73.35
E1=luban173b-etcd1 E2=luban173b-etcd2 E3=luban173b-etcd3
M=luban173b-redis-m R=luban173b-redis-r

Q() { printf '\n$ %s\n' "$*"; }
docker network inspect "$NET" >/dev/null 2>&1 || docker network create --subnet 172.38.73.0/24 "$NET" >/dev/null

start_etcd() {
  local name=$1 ip=$2 n=$3
  docker run -d --name "$name" --network "$NET" --ip "$ip" quay.io/coreos/etcd:v3.5.16 \
    etcd --name "$n" --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://${ip}:2379 \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://${ip}:2380 \
    --initial-cluster c1=http://${IP1}:2380,c2=http://${IP2}:2380,c3=http://${IP3}:2380 \
    --initial-cluster-state new --initial-cluster-token luban173b \
    --heartbeat-interval 250 --election-timeout 2500 >/dev/null
}
for pair in "$E1 $IP1 c1" "$E2 $IP2 c2" "$E3 $IP3 c3"; do
  set -- $pair
  docker ps -a --format '{{.Names}}' | grep -qx "$1" || start_etcd "$1" "$2" "$3"
done
docker ps -a --format '{{.Names}}' | grep -qx "$M" || docker run -d --name "$M" --network "$NET" --ip "$IPM" redis:7.4.1 redis-server --appendonly yes >/dev/null
docker ps -a --format '{{.Names}}' | grep -qx "$R" || docker run -d --name "$R" --network "$NET" --ip "$IPR" redis:7.4.1 redis-server --appendonly yes --replicaof "$IPM" 6379 --replica-read-only no >/dev/null
for c in "$E1" "$E2" "$E3" "$M" "$R"; do docker start "$c" >/dev/null 2>&1 || true; done
for n in 1 2 3; do
  for i in $(seq 1 30); do
    docker exec luban173b-etcd$n etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=2s endpoint health >/dev/null 2>&1 && break
    sleep 1
  done
done
for i in $(seq 1 30); do
  docker exec "$M" redis-cli info replication 2>/dev/null | tr -d '\r' | grep -q '^connected_slaves:1$' && break
  sleep 1
done
docker exec "$R" redis-cli config set replica-read-only no >/dev/null

E1C() { docker exec "$E1" etcdctl --endpoints=http://127.0.0.1:2379 "$@"; }
E3C() { docker exec "$E3" etcdctl --endpoints=http://127.0.0.1:2379 "$@"; }

Q 'docker exec luban173b-etcd1 etcdctl --endpoints=http://127.0.0.1:2379 put order:7 CREATED-beijing'
E1C put order:7 CREATED-beijing
Q 'docker exec luban173b-etcd3 etcdctl --endpoints=http://127.0.0.1:2379 --consistency=s get order:7'
E3C --consistency=s get order:7
Q 'docker exec luban173b-redis-m redis-cli set cart:u1 beijing:apple'
docker exec "$M" redis-cli set cart:u1 beijing:apple
Q 'docker exec luban173b-redis-r redis-cli get cart:u1'
docker exec "$R" redis-cli get cart:u1

echo; echo '===== 分区：把 etcd c3 与 Redis 从库分别断网 ====='
Q "docker network disconnect -f $NET $E3"; docker network disconnect -f "$NET" "$E3" 2>/dev/null || true
Q "docker network disconnect -f $NET $R";  docker network disconnect -f "$NET" "$R" 2>/dev/null || true
sleep 5

echo; echo '===== CP：多数派可写，少数派拒写 ====='
Q 'docker exec luban173b-etcd1 etcdctl --endpoints=http://127.0.0.1:2379 put order:7 PAID-beijing'
E1C put order:7 PAID-beijing
Q 'docker exec luban173b-etcd3 etcdctl --endpoints=http://127.0.0.1:2379 --consistency=l --command-timeout=3s get order:7'
E3C --consistency=l --command-timeout=3s get order:7 2>&1
Q 'docker exec luban173b-etcd3 etcdctl --endpoints=http://127.0.0.1:2379 --command-timeout=3s put order:7 PAID-shanghai'
E3C --command-timeout=3s put order:7 PAID-shanghai 2>&1
Q 'docker exec luban173b-etcd3 etcdctl --endpoints=http://127.0.0.1:2379 --consistency=s get order:7'
E3C --consistency=s get order:7

echo; echo '===== AP：两侧都收下，数据分叉 ====='
Q 'docker exec luban173b-redis-r redis-cli set cart:u1 shanghai:apple,banana'
docker exec "$R" redis-cli set cart:u1 shanghai:apple,banana
Q 'docker exec luban173b-redis-m redis-cli set cart:u1 beijing:apple'
docker exec "$M" redis-cli set cart:u1 beijing:apple
Q 'docker exec luban173b-redis-r redis-cli get cart:u1'
docker exec "$R" redis-cli get cart:u1

echo; echo '===== 恢复：重新接回网络 ====='
Q "docker network connect --ip $IP3 $NET $E3"; docker network connect --ip "$IP3" "$NET" "$E3"
Q "docker network connect --ip $IPR $NET $R";  docker network connect --ip "$IPR" "$NET" "$R"
for i in $(seq 1 20); do E3C --consistency=l --command-timeout=2s get order:7 >/dev/null 2>&1 && break; sleep 1; done
for i in $(seq 1 20); do
  docker exec "$M" redis-cli info replication 2>/dev/null | tr -d '\r' | grep -q '^slave0:.*state=online' && break
  sleep 1
done
# 等从库真正追平：只看 state=online 不够，值可能还没被主库覆盖
for i in $(seq 1 30); do
  v=$(docker exec "$R" redis-cli get cart:u1 2>/dev/null | tr -d '\r')
  [ "$v" = "beijing:apple" ] && break
  sleep 1
done
Q 'docker exec luban173b-etcd3 etcdctl --endpoints=http://127.0.0.1:2379 --consistency=l get order:7'
E3C --consistency=l get order:7
Q 'docker exec luban173b-redis-r redis-cli get cart:u1'
docker exec "$R" redis-cli get cart:u1
Q 'docker exec luban173b-redis-m redis-cli get cart:u1'
docker exec "$M" redis-cli get cart:u1

echo; echo '===== 可退：把从库改回只读，禁止少数派写入 ====='
Q 'docker exec luban173b-redis-r redis-cli config set replica-read-only yes'
docker exec "$R" redis-cli config set replica-read-only yes
Q 'docker exec luban173b-redis-r redis-cli set cart:u1 should-fail'
docker exec "$R" redis-cli set cart:u1 should-fail 2>&1
Q 'docker exec luban173b-redis-r redis-cli config get replica-read-only'
docker exec "$R" redis-cli config get replica-read-only | tr -d '\r' | tail -2

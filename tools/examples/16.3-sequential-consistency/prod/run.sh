#!/usr/bin/env bash
# 16.3 生产版：etcd 3.5.16 三节点，隔离一个成员后对比本地读与线性一致读。
# 只新建网络与容器；不删除任何容器、镜像、网络、目录或数据。
CN=luban163c-c-net
XN=luban163c-x-net
IMG=quay.io/coreos/etcd:v3.5.16
E1=luban163c-e1
E2=luban163c-e2
E3=luban163c-e3
C1=172.46.63.11
C2=172.46.63.12
C3=172.46.63.13
X3=172.47.63.13
CLUSTER="e1=http://$C1:2380,e2=http://$C2:2380,e3=http://$C3:2380"
CTL=/usr/local/bin/etcdctl

docker network create --driver bridge --subnet 172.46.63.0/24 "$CN"
docker network create --driver bridge --subnet 172.47.63.0/24 "$XN"

# 三个成员都用静态 IP 配置，避开容器内 DNS 解析。
docker run -d --name "$E1" --network "$CN" --ip "$C1" "$IMG" \
  /usr/local/bin/etcd --name e1 --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls "http://$C1:2379" \
  --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls "http://$C1:2380" \
  --initial-cluster "$CLUSTER" --initial-cluster-state new --initial-cluster-token luban163c-token
docker run -d --name "$E2" --network "$CN" --ip "$C2" "$IMG" \
  /usr/local/bin/etcd --name e2 --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls "http://$C2:2379" \
  --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls "http://$C2:2380" \
  --initial-cluster "$CLUSTER" --initial-cluster-state new --initial-cluster-token luban163c-token
docker run -d --name "$E3" --network "$CN" --ip "$C3" "$IMG" \
  /usr/local/bin/etcd --name e3 --data-dir /etcd-data \
  --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls "http://$C3:2379" \
  --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls "http://$C3:2380" \
  --initial-cluster "$CLUSTER" --initial-cluster-state new --initial-cluster-token luban163c-token
docker network connect --ip "$X3" "$XN" "$E3"

echo '######## 0. 版本与集群健康 ########'
docker exec "$E3" "$CTL" version 2>&1 | head -4
docker exec "$E3" "$CTL" --endpoints="$C1:2379,$C2:2379,$C3:2379" endpoint health --cluster 2>&1

echo '######## 1. 正常时：写 v1，本地读也是 v1 ########'
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 put /config v1 2>&1
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 --consistency=s get /config 2>&1

echo '######## 2. 把 e3 从集群网断开，只留客户端网 ########'
docker network disconnect "$CN" "$E3"
sleep 2

echo '######## 3. e1/e2 还能凑多数派，写 v2 ########'
REV=$(docker exec "$E1" "$CTL" --endpoints=127.0.0.1:2379 -w fields put /config v2 2>&1 | tee /dev/stderr | sed -n 's/.*"Revision" : \([0-9]*\).*/\1/p')
echo "captured_revision=$REV"

echo '######## 4. e3 本地读：旧值 v1 ########'
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 --consistency=s get /config 2>&1

echo '######## 5. e3 默认线性一致读：2 秒后失败 ########'
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 --command-timeout=2s --dial-timeout=2s get /config 2>&1

echo '######## 6. e3 指定写返回的 revision：拒绝静默旧读 ########'
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 --consistency=s --rev="$REV" get /config 2>&1

echo '######## 7. 可退：把 e3 接回集群网 ########'
docker network connect --ip "$C3" "$CN" "$E3"
sleep 5
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 --consistency=s get /config 2>&1
docker exec "$E3" "$CTL" --endpoints=127.0.0.1:2379 get /config 2>&1

set -e
docker rm -f luban53-az-a >/dev/null 2>&1 || true
docker network rm luban53-net >/dev/null 2>&1 || true
docker network create luban53-net >/dev/null
docker run -d --rm --name luban53-az-a --network luban53-net --cap-add NET_ADMIN alpine:3.20 sh -c 'apk add --no-cache iproute2 >/dev/null 2>&1; sleep 1800' >/dev/null
GW=$(docker inspect -f '{{index .NetworkSettings.Networks "luban53-net" "Gateway"}}' luban53-az-a)
echo "gateway=$GW  (同一 Docker 网络内，等价于未跨故障域的基线)"
echo "=== baseline ping -c 20 ==="
docker exec luban53-az-a ping -c 20 -i 0.2 -q "$GW" 2>&1 | tail -4
echo "=== tc: 出方向注入 1.5ms 固定时延 ==="
docker exec luban53-az-a tc qdisc add dev eth0 root netem delay 1.5ms
docker exec luban53-az-a tc qdisc show dev eth0
echo "=== ping -c 20 after netem ==="
docker exec luban53-az-a ping -c 20 -i 0.2 -q "$GW" 2>&1 | tail -4
echo "=== cleanup self-created only ==="
docker rm -f luban53-az-a >/dev/null
docker network rm luban53-net >/dev/null
echo REMOVED_SELF_CREATED_ONLY

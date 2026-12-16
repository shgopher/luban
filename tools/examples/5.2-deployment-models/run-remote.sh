#!/bin/bash
# 远程 Ubuntu 上的 5.2 沙盘验证：只创建 luban52-* 资源，不删任何既有内容。
D=/root/luban52-20261216
echo "=== ENV ==="
date -u '+%Y-%m-%dT%H:%M:%SZ'
uname -sr
docker --version
docker info --format 'server={{.ServerVersion}} driver={{.Driver}}'

echo "=== NETWORK CREATE ==="
docker network create --driver bridge --subnet 172.31.52.0/24 luban52-priv
docker network create --driver bridge --subnet 172.31.53.0/24 luban52-pub
docker network create --driver bridge --subnet 172.31.54.0/24 luban52-isolated
for n in luban52-priv luban52-pub luban52-isolated; do
  docker network inspect "$n" --format '{{.Name}} {{range .IPAM.Config}}{{.Subnet}}{{end}}'
done

echo "=== SHARED CONFIG SERVICE ==="
mkdir -p "$D/www"
printf 'app-config-v1\n' > "$D/www/cfg"
docker run -d --name luban52-cfg --network luban52-priv -v "$D/www:/www:ro" alpine:3.20 httpd -f -p 80 -h /www
docker network connect luban52-pub luban52-cfg
docker inspect luban52-cfg --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}={{$v.IPAddress}} {{end}}'
echo "cfg via priv: $(docker exec luban52-cfg wget -qO- localhost/cfg)"

echo "=== TWO ENVS BOOT ==="
docker run -d --name luban52-app-priv --network luban52-priv alpine:3.20 sh -c 'wget -q -O /tmp/cfg http://luban52-cfg/cfg && echo "boot: $(cat /tmp/cfg)" > /tmp/boot.log && sleep 3600'
docker run -d --name luban52-app-pub --network luban52-pub alpine:3.20 sh -c 'wget -q -O /tmp/cfg http://luban52-cfg/cfg && echo "boot: $(cat /tmp/cfg)" > /tmp/boot.log && sleep 3600'
sleep 3
docker exec luban52-app-priv cat /tmp/boot.log
docker exec luban52-app-pub cat /tmp/boot.log

echo "=== FAIL 1: WRONG CONFIG ADDRESS ==="
docker run --rm --network luban52-priv alpine:3.20 sh -c 'wget -O /tmp/cfg http://127.0.0.1/cfg; echo "exit=$?"'

echo "=== FAIL 2: ENV NOT ATTACHED TO SHARED PLANE ==="
docker run --rm --network luban52-isolated alpine:3.20 sh -c 'wget -O /tmp/cfg http://luban52-cfg/cfg; echo "exit=$?"'

echo "=== CROSS-ENV NETWORK BEFORE LINK ==="
docker run -d --name luban52-dst --network luban52-pub alpine:3.20 sh -c 'nc -l -p 9000 > /tmp/recv.bin; echo done > /tmp/recv.done; sleep 3600'
docker run -d --name luban52-src --network luban52-priv alpine:3.20 sleep 3600
DIP=$(docker inspect -f '{{(index .NetworkSettings.Networks "luban52-pub").IPAddress}}' luban52-dst)
echo "dst_ip=$DIP"
docker exec luban52-src sh -c "nc -w 3 -v $DIP 9000 </dev/null; echo exit=\$?"

echo "=== LINK NETWORK THEN TRANSFER 16 MiB ==="
docker network connect luban52-pub luban52-src
docker exec luban52-src sh -c "dd if=/dev/zero bs=1M count=16 2>/dev/null | nc -w 15 $DIP 9000; echo exit=\$?"
sleep 2
BYTES=$(docker exec luban52-dst sh -c 'wc -c < /tmp/recv.bin' | tr -d '[:space:]')
echo "recv_bytes=$BYTES"
docker exec luban52-dst cat /tmp/recv.done
awk -v b="$BYTES" -v rate=0.64 'BEGIN{gb=b/1024/1024/1024; printf "transfer=%.1fMiB=%.6fGB assume_rate=%.2fCNY_per_GB month_1TB_day=%.0fGB cost=%.0fCNY_per_month\n", b/1048576, gb, rate, 30000, 30000*rate}'

echo "=== SELF SERVICE PROVISION TIME ==="
/usr/bin/time -f 'docker_run_elapsed=%es exit=%x' docker run --rm alpine:3.20 true

echo "=== SELF CREATED CONTAINERS ==="
docker ps --filter 'name=luban52' --format '{{.Names}} {{.Status}} {{.Networks}}'
echo "=== END ==="

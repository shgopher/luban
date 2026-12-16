#!/bin/bash
# 远程沙盘验证 v2：alpine 的 httpd 要显式写 busybox httpd；分三段跑，避免远程高负载下一次 ssh 超时。
D=/root/luban52-20261216
STAGE=$1

if [ "$STAGE" = "1" ]; then
  echo "=== STAGE1 ENV ==="
  date -u '+%Y-%m-%dT%H:%M:%SZ'
  uname -sr
  docker --version
  docker info --format 'server={{.ServerVersion}} driver={{.Driver}}'
  echo "=== STAGE1 NETWORKS ==="
  # 复用 attempt1 已建的三张网，不重复创建、不删除任何既有资源
  for n in luban52-priv luban52-pub luban52-isolated; do
    docker network inspect "$n" --format '{{.Name}} {{range .IPAM.Config}}{{.Subnet}}{{end}}'
  done
  echo "=== STAGE1 SHARED CONFIG ==="
  mkdir -p "$D/www"
  printf 'app-config-v1\n' > "$D/www/cfg"
  docker run -d --name luban52d-cfg --network luban52-priv -v "$D/www:/usr/share/nginx/html:ro" nginx:alpine
  docker network connect luban52-pub luban52d-cfg
  docker inspect luban52d-cfg --format '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}={{$v.IPAddress}} {{end}}'
  echo "cfg via priv: $(docker exec luban52d-cfg wget -qO- localhost/cfg)"
  echo "=== STAGE1 TWO ENVS BOOT ==="
  docker run -d --name luban52d-app-priv --network luban52-priv alpine:3.20 sh -c 'wget -q -O /tmp/cfg http://luban52d-cfg/cfg && echo "boot: $(cat /tmp/cfg)" > /tmp/boot.log && sleep 1800'
  docker run -d --name luban52d-app-pub --network luban52-pub alpine:3.20 sh -c 'wget -q -O /tmp/cfg http://luban52d-cfg/cfg && echo "boot: $(cat /tmp/cfg)" > /tmp/boot.log && sleep 1800'
  sleep 3
  docker exec luban52d-app-priv cat /tmp/boot.log
  docker exec luban52d-app-pub cat /tmp/boot.log
  docker ps --filter 'name=luban52b' --format '{{.Names}} {{.Status}} {{.Networks}}'
  echo "=== STAGE1 END ==="
fi

if [ "$STAGE" = "2" ]; then
  echo "=== STAGE2 FAIL 1: WRONG CONFIG ADDRESS ==="
  docker run --rm --network luban52-priv alpine:3.20 sh -c 'wget -O /tmp/cfg http://127.0.0.1/cfg; echo "exit=$?"'
  echo "=== STAGE2 FAIL 2: ENV NOT ON SHARED PLANE ==="
  docker run --rm --network luban52-isolated alpine:3.20 sh -c 'wget -O /tmp/cfg http://luban52d-cfg/cfg; echo "exit=$?"'
  echo "=== STAGE2 SELF SERVICE PROVISION TIME ==="
  /usr/bin/time -f 'docker_run_elapsed=%es exit=%x' docker run --rm alpine:3.20 true
  echo "=== STAGE2 END ==="
fi

if [ "$STAGE" = "3" ]; then
  echo "=== STAGE3 CROSS-ENV BEFORE LINK ==="
  docker run -d --name luban52d-dst --network luban52-pub alpine:3.20 sh -c 'nc -l -p 9000 > /tmp/recv.bin; echo done > /tmp/recv.done; sleep 1800'
  docker run -d --name luban52d-src --network luban52-priv alpine:3.20 sleep 1800
  DIP=$(docker inspect -f '{{(index .NetworkSettings.Networks "luban52-pub").IPAddress}}' luban52d-dst)
  echo "dst_ip=$DIP"
  docker exec luban52d-src sh -c "nc -w 3 -v $DIP 9000 </dev/null; echo exit=\$?"
  echo "=== STAGE3 LINK NETWORK THEN 16 MiB TRANSFER ==="
  docker network connect luban52-pub luban52d-src
  docker exec luban52d-src sh -c "dd if=/dev/zero bs=1M count=16 2>/dev/null | nc -w 15 $DIP 9000; echo exit=\$?"
  sleep 2
  BYTES=$(docker exec luban52d-dst sh -c 'wc -c < /tmp/recv.bin' | tr -d '[:space:]')
  echo "recv_bytes=$BYTES"
  docker exec luban52d-dst cat /tmp/recv.done
  awk -v b="$BYTES" -v rate=0.64 'BEGIN{gb=b/1024/1024/1024; printf "transfer=%.1fMiB=%.6fGB assume_rate=%.2fCNY_per_GB month_1TB_day=%.0fGB cost=%.0fCNY_per_month\n", b/1048576, gb, rate, 30000, 30000*rate}'
  docker ps --filter 'name=luban52b' --format '{{.Names}} {{.Status}} {{.Networks}}'
  echo "=== STAGE3 END ==="
fi

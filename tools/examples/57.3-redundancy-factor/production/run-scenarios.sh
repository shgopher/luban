#!/bin/sh
# 在远程服务器上跑完 57.3 生产版的全部场景；栈（13 个 backend + nginx）需已启动
set -eu
BASE=/root/luban573
PROD=$BASE/production
CONF=$BASE/nginx/nginx.conf
URL=http://127.0.0.1:18173/
LG="$PROD/loadgen/loadgen -url $URL -qps 150 -secs 6"

conf() { # conf a b c：每 AZ 节点数，例如 5 4 4 是 13 台
  sh "$PROD/gen-nginx-conf.sh" "$1" "$2" "$3" > "$CONF"
  docker exec luban573-nginx nginx -s reload 2>/dev/null
  sleep 0.6
}
start_nodes() { for n in "$@"; do docker start "luban573-$n" >/dev/null 2>&1 || true; done; }
stop_nodes()  { for n in "$@"; do docker stop "luban573-$n" >/dev/null; done; }

echo "=== S1 基线：13 台全活，每秒 150 个 × 6 轮 ==="
start_nodes a1 a2 a3 a4 a5 b1 b2 b3 b4 c1 c2 c3 c4
conf 5 4 4
$LG

echo; echo "=== S2 挂 1 台：停掉 b1 ==="
stop_nodes b1
$LG

echo; echo "=== S3 挂 1 个 AZ：13 台配置下停掉 AZ-A 的 5 台 ==="
start_nodes b1
conf 5 4 4
stop_nodes a1 a2 a3 a4 a5
$LG

echo; echo "=== 失败路径 1：只做 N+1、不做 AZ 冗余（9 台，每 AZ 3 台），停掉 AZ-A ==="
start_nodes a1 a2 a3 a4 a5
conf 3 3 3
stop_nodes a1 a2 a3
$LG
start_nodes a1 a2 a3

echo; echo "=== 失败路径 2：只做 3AZ（12 台，每 AZ 4 台），先停 AZ-A 再停 b1 ==="
conf 4 4 4
stop_nodes a1 a2 a3 a4
echo "--- 2a：只停 AZ-A，剩 8 台 ---"
$LG
echo "--- 2b：再停 b1，剩 7 台 ---"
stop_nodes b1
$LG
start_nodes a1 a2 a3 a4 b1

echo; echo "=== 可退：恢复 13 台配置与全部节点，重新压测 ==="
conf 5 4 4
$LG
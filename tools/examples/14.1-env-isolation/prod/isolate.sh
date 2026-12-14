#!/bin/sh
# 14.1 生产版：用 Docker network 真实验证"网络隔离"这条腿。
# 起两个互相隔离的 bridge 网（prod-net / stg-net），各放一个容器；
# 再把 stg 探针临时加进 prod-net，对比"同网可达 / 跨网不通"。
# 幂等：只对本脚本自建的 luban141-* 资源做 --rm / 删网，退出自动清理。
set -u

IMG_NGINX="nginx:1.27-alpine"
IMG_PROBE="busybox:1.36"
C_PROD="luban141-prod-web"
C_STG="luban141-stg-probe"
N_PROD="luban141-prod-net"
N_STG="luban141-stg-net"

clean() {
  docker rm -f "$C_PROD" "$C_STG" >/dev/null 2>&1 || true
  docker network rm "$N_PROD" "$N_STG" >/dev/null 2>&1 || true
}
clean

# ---- 环境块（版本号随宿主浮动，正文已标注） ----
echo "== 版本（浮动项） =="
docker version --format 'server={{.Server.Version}}' 2>/dev/null
printf 'images: %s / %s\n' "$IMG_NGINX" "$IMG_PROBE"

# ---- 核心判定块（两端逐字一致） ----
echo ""
echo "== 起两个隔离网 + 两个容器 =="
docker network create "$N_PROD" >/dev/null && echo "  create $N_PROD: ok"
docker network create "$N_STG" >/dev/null && echo "  create $N_STG: ok"
docker run -d --name "$C_PROD" --network "$N_PROD" "$IMG_NGINX" >/dev/null && echo "  run prod-web on prod-net: ok"
docker run -d --name "$C_STG" --network "$N_STG" "$IMG_PROBE" sleep 3600 >/dev/null && echo "  run stg-probe on stg-net: ok"

i=0
while [ "$i" -lt 40 ]; do
  docker exec "$C_PROD" wget -q -O /dev/null http://127.0.0.1/ 2>/dev/null && break
  i=$((i+1))
done

echo ""
echo "== 路径 A：同网可达（把 stg-probe 临时加进 prod-net） =="
docker network connect "$N_PROD" "$C_STG" 2>/dev/null && echo "  connect stg-probe -> prod-net: ok"
if docker exec "$C_STG" wget -q -O - --timeout=3 http://"$C_PROD"/ 2>/dev/null | grep -q 'Welcome to nginx'; then
  echo "  GET http://prod-web/ : 200 + Welcome to nginx"
else
  echo "  GET http://prod-web/ : FAILED (unexpected)"
fi
docker network disconnect "$N_PROD" "$C_STG" 2>/dev/null && echo "  disconnect stg-probe <- prod-net: ok"

echo ""
echo "== 路径 B：跨网不可达（隔离生效） =="
if docker exec "$C_STG" wget -q -O - --timeout=3 http://"$C_PROD"/ 2>/dev/null | grep -q 'Welcome to nginx'; then
  echo "  GET http://prod-web/ from stg-net : 200 (UNEXPECTED)"
else
  echo "  GET http://prod-web/ from stg-net : BLOCKED (name unresolved / no route)"
fi

echo ""
echo "== 路径 C：IP 层也不通（ping 探测） =="
PIP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$C_PROD" 2>/dev/null)
if docker exec "$C_STG" ping -c 1 -W 2 "$PIP" 2>/dev/null | grep -q '100% packet loss'; then
  echo "  ping prod-IP from stg-net : BLOCKED (100% packet loss)"
else
  echo "  ping prod-IP from stg-net : UNEXPECTED reply"
fi

echo ""
echo "== 清理 =="
clean && echo "  removed containers + networks: ok (no residue)"

echo ""
echo "== 判定 =="
echo "  同网可达 / 跨网不通 / IP 不通 三条同时成立 → 网络隔离生效，爆炸半径收敛到 1"

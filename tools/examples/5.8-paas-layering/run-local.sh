#!/usr/bin/env bash
# 5.8 生产版本地兜底：远程 Docker 守护进程被高负载拖住时用这份
set -u
ROOT=/Users/shgopher/Desktop/family/luban/tools/examples/5.8-paas-layering
P=/tmp/luban58-local
NET=luban58-local-net
EDGE=luban58-local-edge
APP1=luban58-local-app-1
APP2=luban58-local-app-2
PREFIX=luban58-local-app-
PORT=18082

ensure() {
  name="$1"; shift
  if docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null | grep -q true; then
    echo "$name already running"
  elif docker inspect "$name" >/dev/null 2>&1; then
    docker start "$name"
  else
    docker run -d --name "$name" "$@"
  fi
}

echo "== env =="
uname -sr
docker version --format 'docker={{.Server.Version}}'
go version
echo

echo "== 0 准备配置 =="
mkdir -p "$P"
cat > "$P/edge.conf" <<'EOF'
server {
    listen 80;
    location = / { default_type text/plain; return 200 "edge=ok\n"; }
    location /app1/ { proxy_pass http://luban58-local-app-1/; }
    location /app2/ { proxy_pass http://luban58-local-app-2/; }
}
EOF
printf 'app=1\n' > "$P/app1.html"
printf 'app=2\n' > "$P/app2.html"
ls -l "$P"
echo

echo "== 1 建网络 =="
docker network inspect "$NET" >/dev/null 2>&1 && echo "network exists" || docker network create "$NET"
echo

echo "== 2 起能力层两个副本 =="
ensure "$APP1" --network "$NET" -v "$P/app1.html:/usr/share/nginx/html/index.html:ro" nginx:alpine
ensure "$APP2" --network "$NET" -v "$P/app2.html:/usr/share/nginx/html/index.html:ro" nginx:alpine
sleep 2
docker ps --filter name=luban58-local-app- --format '{{.Names}} {{.Status}}'
echo

echo "== 3 起流量接入（边缘） =="
ensure "$EDGE" --network "$NET" -p ${PORT}:80 -v "$P/edge.conf:/etc/nginx/conf.d/default.conf:ro" nginx:alpine
sleep 2
docker ps --filter "name=$EDGE" --format '{{.Names}} {{.Status}} {{.Ports}}'
curl -sS --max-time 5 http://127.0.0.1:${PORT}/
curl -sS --max-time 5 http://127.0.0.1:${PORT}/app1/
curl -sS --max-time 5 http://127.0.0.1:${PORT}/app2/
echo

echo "== 4 生命周期管理：观察稳态 =="
cd "$ROOT/prod"
PREFIX="$PREFIX" DESIRED=2 ./controller-local observe
echo

echo "== 5 漂移：停掉能力层副本 2 =="
docker stop "$APP2"
PREFIX="$PREFIX" DESIRED=2 ./controller-local observe
echo "edge -> app2（没有控制器补位）:"
curl -sS -o "$P/app2-down.txt" -w 'http_code=%{http_code}\n' --max-time 5 http://127.0.0.1:${PORT}/app2/ || true
sed -n '1,2p' "$P/app2-down.txt"
echo

echo "== 6 控制器拟合：一步步拉回目标 =="
PREFIX="$PREFIX" DESIRED=2 ./controller-local reconcile
docker ps --filter name=luban58-local-app- --format '{{.Names}} {{.Status}}'
curl -sS --max-time 5 http://127.0.0.1:${PORT}/app2/
echo

echo "== 7 失败路径 A：流量接入没起 =="
docker stop "$EDGE" >/dev/null
curl -sS --max-time 3 http://127.0.0.1:${PORT}/ 2>&1; echo "curl_exit=$?"
docker start "$EDGE" >/dev/null
sleep 1
curl -sS --max-time 5 http://127.0.0.1:${PORT}/
echo

echo "== 8 失败路径 B：目标副本数写错成 3，但能力层只有 2 个 =="
PREFIX="$PREFIX" DESIRED=3 ./controller-local observe
echo

echo "== 结束：只动自建对象，清理命令见 README =="

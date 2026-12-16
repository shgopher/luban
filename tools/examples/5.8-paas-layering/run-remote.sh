#!/usr/bin/env bash
# 5.8 生产版：远程 Ubuntu + Docker 跑「流量接入 → 生命周期管理 → 控制器 → 能力层」
# 用法：ssh root@<host> 'bash -s' < run-remote.sh
set -u
P=/root/luban58-20261216
NET=luban58-net
EDGE=luban58-edge
APP1=luban58-app-1
APP2=luban58-app-2
PORT=18081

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
curl --version | head -1
echo

echo "== 0 准备配置 =="
mkdir -p "$P"
cat > "$P/edge.conf" <<'EOF'
server {
    listen 80;
    location = / { default_type text/plain; return 200 "edge=ok\n"; }
    location /app1/ { proxy_pass http://luban58-app-1/; }
    location /app2/ { proxy_pass http://luban58-app-2/; }
}
EOF
printf 'app=1\n' > "$P/app1.html"
printf 'app=2\n' > "$P/app2.html"
ls -l "$P"
echo

echo "== 1 建网络 =="
docker network inspect "$NET" >/dev/null 2>&1 && echo "network exists" || docker network create "$NET"
echo

echo "== 2 起能力层两个副本（先有服务，边缘才能解析 upstream） =="
ensure "$APP1" --network "$NET" -v "$P/app1.html:/usr/share/nginx/html/index.html:ro" nginx:alpine
ensure "$APP2" --network "$NET" -v "$P/app2.html:/usr/share/nginx/html/index.html:ro" nginx:alpine
sleep 2
docker ps --filter name=luban58-app- --format '{{.Names}} {{.Status}}'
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
cd "$P/prod"
DESIRED=2 ./controller observe
echo

echo "== 5 漂移：停掉能力层副本 2 =="
docker stop "$APP2"
DESIRED=2 ./controller observe
echo "edge -> app2（没有控制器补位）:"
curl -sS -o "$P/app2-down.txt" -w 'http_code=%{http_code}\n' --max-time 5 http://127.0.0.1:${PORT}/app2/ || true
sed -n '1,2p' "$P/app2-down.txt"
echo

echo "== 6 控制器拟合：一步步拉回目标 =="
DESIRED=2 ./controller reconcile
docker ps --filter name=luban58-app- --format '{{.Names}} {{.Status}}'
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
DESIRED=3 ./controller observe
echo

echo "== 结束：不删任何远程既有对象；清理命令见 README =="

#!/bin/bash
# 8.10 生产版：固定版本 nginx 的正反代理对照。
# 前置：Docker 可用；nginx:1.27.5-alpine 镜像已存在（或可拉取）。
set -u
BASE="$(cd "$(dirname "$0")" && pwd)"
NAME="luban810-nginx-20261214"

echo '$ docker --version'
docker --version
echo '$ curl --version | head -1'
curl --version | head -1

if ! docker ps -a --format '{{.Names}}' | grep -qx "$NAME"; then
  echo '$ docker run -d --name '"$NAME"' -p ... nginx:1.27.5-alpine'
  docker run -d --name "$NAME" \
    -p 18080:8080 -p 18081:8081 -p 19101:9101 -p 19102:9102 \
    nginx:1.27.5-alpine >/dev/null
  sleep 1
fi
echo '$ docker cp "$BASE/nginx.conf" '"$NAME"':/etc/nginx/nginx.conf'
docker cp "$BASE/nginx.conf" "$NAME":/etc/nginx/nginx.conf
echo '$ docker exec '"$NAME"' nginx -s reload'
docker exec "$NAME" nginx -s reload 2>&1
echo '$ docker exec '"$NAME"' nginx -v'
docker exec "$NAME" nginx -v 2>&1
echo

for port in 18081 18080; do
  echo "=== proxy port $port ==="
  for path in /api/users/1 /api-internal/debug /apix /api/login; do
    echo "\$ curl -sS -H 'X-Forwarded-For: 8.8.8.8' -H 'Connection: X-Debug' -H 'X-Debug: 1' -i http://127.0.0.1:${port}${path}"
    curl --noproxy '*' -sS \
      -H 'X-Forwarded-For: 8.8.8.8' \
      -H 'Connection: X-Debug' \
      -H 'X-Debug: 1' \
      -i "http://127.0.0.1:${port}${path}" 2>&1 \
      | grep -E '^(HTTP/|Location:|svc=|api root)'
    echo
  done
done

echo '=== 失败路径 1：配置语法错误被 nginx -t 挡下 ==='
echo '$ docker run --rm -v "$BASE:/etc/nginx:ro" nginx:1.27.5-alpine nginx -t -c /etc/nginx/nginx-broken.conf'
docker run --rm -v "$BASE:/etc/nginx:ro" nginx:1.27.5-alpine \
  nginx -t -c /etc/nginx/nginx-broken.conf 2>&1 | grep -E 'nginx:|configuration file'
echo "exit=${PIPESTATUS[0]}"
echo

echo '=== 失败路径 2：把坏配置加载进运行中的容器，reload 失败、旧配置继续服务 ==='
echo '$ docker cp "$BASE/nginx-broken.conf" '"$NAME"':/etc/nginx/nginx.conf && docker exec '"$NAME"' nginx -s reload'
docker cp "$BASE/nginx-broken.conf" "$NAME":/etc/nginx/nginx.conf
docker exec "$NAME" nginx -s reload 2>&1
echo '$ curl -sS -o /dev/null -w "%{http_code}\n" http://127.0.0.1:18080/api/users/1'
curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18080/api/users/1
echo

echo '=== 回滚演练：把仓库里的固定配置拷回容器并 reload ==='
echo '$ docker cp "$BASE/nginx.conf" '"$NAME"':/etc/nginx/nginx.conf'
docker cp "$BASE/nginx.conf" "$NAME":/etc/nginx/nginx.conf
echo '$ docker exec '"$NAME"' nginx -s reload'
docker exec "$NAME" nginx -s reload 2>&1
echo '$ curl -sS -o /dev/null -w "%{http_code}\n" http://127.0.0.1:18080/api/users/1'
curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18080/api/users/1

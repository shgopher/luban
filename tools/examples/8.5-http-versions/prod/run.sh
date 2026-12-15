#!/usr/bin/env bash
set -euo pipefail

# 生产版：Caddy 2.10.2 同时监听 h1/h2/h3。只新建自己的目录、证书和容器；不删除既有内容。
ROOT="${ROOT:-/root/luban85-verify-20261214/prod}"
H1_PORT="${H1_PORT:-443}"
FALLBACK_PORT="${FALLBACK_PORT:-18449}"
IMAGE="caddy:2.10.2-alpine"

mkdir -p "$ROOT/certs"

echo "== 版本 =="
docker image inspect "$IMAGE" --format 'caddy={{index .RepoDigests 0}}' 2>/dev/null || docker image inspect "$IMAGE" --format 'caddy={{.Id}}'
openssl version
curl --version | head -1

if [ ! -f "$ROOT/certs/cert.pem" ]; then
  openssl req -x509 -newkey rsa:2048 -keyout "$ROOT/certs/key.pem" -out "$ROOT/certs/cert.pem" \
    -days 30 -nodes -subj '/CN=localhost' \
    -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1' >/dev/null 2>&1
fi
echo "== 证书 SAN =="
openssl x509 -in "$ROOT/certs/cert.pem" -noout -subject -ext subjectAltName

full_name="luban85-caddy-full-$H1_PORT"
fallback_name="luban85-caddy-h1h2-$FALLBACK_PORT"
for spec in "$full_name|$H1_PORT|$ROOT/Caddyfile" "$fallback_name|$FALLBACK_PORT|$ROOT/Caddyfile-h1h2"; do
  IFS='|' read -r name port cfg <<<"$spec"
  if ! docker ps -a --format '{{.Names}}' | grep -qx "$name"; then
    docker run -d --name "$name" \
      -p "$port:443/tcp" -p "$port:443/udp" \
      -v "$cfg:/etc/caddy/Caddyfile:ro" \
      -v "$ROOT/certs:/etc/caddy/certs:ro" \
      "$IMAGE" >/dev/null
  elif ! docker ps --format '{{.Names}}' | grep -qx "$name"; then
    docker start "$name" >/dev/null
  fi
done
sleep 3

echo "== h1/h2/h3 同一 URL =="
URL="https://localhost:$H1_PORT/"
curl -4 -sk --http1.1 -w ' curl_http_version=%{http_version}\n' "$URL"
curl -4 -sk --http2 -w ' curl_http_version=%{http_version}\n' "$URL"
curl -4 -sk --http2 -D- "$URL" | grep -i '^alt-svc:'
(cd "$ROOT" && ./h3client/h3client "$URL")

echo "== 失败路径1：只开 h1/h2 时，h3 握手失败，h2 正常 =="
curl -4 -sk --http2 -w ' curl_http_version=%{http_version}\n' "https://localhost:$FALLBACK_PORT/"
(cd "$ROOT" && ./h3client/h3client "https://localhost:$FALLBACK_PORT/" || true)

echo "== 失败路径2：只信内部CA的客户端遇到自签证书 =="
curl -4 -sS --http2 "https://localhost:$H1_PORT/" 2>&1 || true

echo "== 可退：保留 h1/h2 配置，停 h3 容器 =="
docker stop "$full_name" >/dev/null
curl -4 -sk --http2 -w ' curl_http_version=%{http_version}\n' "https://localhost:$FALLBACK_PORT/"

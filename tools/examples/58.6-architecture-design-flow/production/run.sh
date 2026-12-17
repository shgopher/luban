#!/usr/bin/env bash
# 一条命令拉起 3 个后端 + Nginx；用 START_CONF 指定首份配置
set -euo pipefail
cd "$(dirname "$0")"
docker build --build-arg GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}" -t luban586-backend:1.0 ./backend
docker network inspect luban586-net >/dev/null 2>&1 || docker network create luban586-net >/dev/null
for n in a b c; do docker rm -f "backend-$n" >/dev/null 2>&1 || true; done
docker rm -f luban586-nginx >/dev/null 2>&1 || true
for n in a b c; do
  docker run -d --name "backend-$n" --network luban586-net \
    -e SERVER_NAME="$(echo "$n" | tr 'a-z' 'A-Z')" luban586-backend:1.0 >/dev/null
done
mkdir -p active
cp "conf/${START_CONF:-app.conf}" active/app.conf
rm -f active/app.conf.bak
docker run -d --name luban586-nginx --network luban586-net -p 18086:80 \
  -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" \
  -v "$PWD/active:/etc/nginx/conf.d:ro" nginx:1.27-alpine >/dev/null
sleep 1
docker exec luban586-nginx nginx -t

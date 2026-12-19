#!/usr/bin/env bash
# 复现 66.8：先跑原理版（断网 Go 容器），再起 Redis + nginx 跑生产版
set -euo pipefail
export PATH="/usr/local/bin:/opt/homebrew/bin:$PATH"
HERE="$(cd "$(dirname "$0")" && pwd)"
HTML=/tmp/luban668-html
rm -rf "$HTML" && mkdir -p "$HTML"

docker run --rm --network none -v "$HERE/principle":/w -w /w golang:1.27.1-bookworm \
  sh -c 'gofmt -l main.go && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'

docker rm -f luban668-redis luban668-nginx >/dev/null 2>&1 || true
docker run -d --name luban668-redis -p 127.0.0.1:16388:6379 redis:8.10.2 \
  redis-server --save '' --appendonly no >/dev/null
until docker exec luban668-redis redis-cli ping >/dev/null 2>&1; do sleep 0.2; done
docker run -d --name luban668-nginx -p 127.0.0.1:39088:80 \
  -v "$HTML":/usr/share/nginx/html:ro \
  -v "$HERE/code/nginx.conf":/etc/nginx/conf.d/default.conf:ro \
  nginx:1.26-alpine >/dev/null
until curl -s -o /dev/null "http://127.0.0.1:39088/"; do sleep 0.2; done

LUBAN668_HTML="$HTML" bash "$HERE/code/deploy_check.sh"

docker rm -f luban668-redis luban668-nginx >/dev/null 2>&1 || true
rm -rf "$HTML"
echo "== cleanup check =="
docker ps -a --format '{{.Names}}' | grep '^luban668' || echo "no luban668 containers"
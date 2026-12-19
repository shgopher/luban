#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
DIR="$(cd "$(dirname "$0")" && pwd)"
docker network create cache47 >/dev/null 2>&1 || true
docker rm -f backend47 nginx47 >/dev/null 2>&1 || true
docker run -d --name backend47 --network cache47 \
  -v "$DIR/backend.conf:/etc/nginx/conf.d/default.conf:ro" \
  -v "$DIR/slow:/usr/share/nginx/html/slow:ro" \
  nginx:1.27-alpine >/dev/null
docker run -d --name nginx47 --network cache47 -p 8080:8080 \
  -v "$DIR/cache.conf:/etc/nginx/conf.d/default.conf:ro" \
  nginx:1.27-alpine >/dev/null
sleep 1

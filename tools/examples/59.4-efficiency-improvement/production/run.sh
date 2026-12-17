#!/usr/bin/env bash
# 用法：在 production/ 目录下执行 bash run.sh
# 前置：能访问 github.com 与 devlake.docker.scarf.sh；主机 ≥2GB 内存 + 4GB swap；已装 docker 与 docker compose。
# 说明：脚本会把官方 compose 文件与 .env 下载到 DEVLAKE_DIR（默认 /opt/devlake），再叠加低内存 override。
set -euo pipefail

VER=v1.0.3-beta19
BASE=https://github.com/apache/devlake/releases/download/$VER
DEVLAKE_DIR=${DEVLAKE_DIR:-/opt/devlake}
HERE=$(cd "$(dirname "$0")" && pwd)

mkdir -p "$DEVLAKE_DIR"
cd "$DEVLAKE_DIR"
[ -f docker-compose.yml ] || curl -fsSLO "$BASE/docker-compose.yml"
[ -f env.example ] || curl -fsSLO "$BASE/env.example"
cp "$HERE/docker-compose.override.yml" docker-compose.override.yml
cp env.example .env
# ENCRYPTION_SECRET 必须是 128 位的随机串，留空启动会报错
if grep -q '^ENCRYPTION_SECRET=$' .env || ! grep -q '^ENCRYPTION_SECRET=.\{128\}' .env; then
  SECRET=$(head -c 200 /dev/urandom | base64 | tr -d '\n/=' | cut -c1-128)
  sed -i "s|^ENCRYPTION_SECRET=.*|ENCRYPTION_SECRET=$SECRET|" .env
fi

echo "== docker compose ps（启动前应为空）=="
docker compose ps

START=$(date +%s)
docker compose up -d
echo
echo "== docker compose up -d 返回耗时 $(( $(date +%s) - START ))s =="

echo
echo "== 等 /ready 返回 200（最长 360 秒）=="
for i in $(seq 1 72); do
  CODE=$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 http://localhost:8080/ready || true)
  if [ "$CODE" = "200" ]; then
    echo "API 就绪：up 之后第 $(( $(date +%s) - START ))s，/ready = $CODE"
    break
  fi
  echo "  t=$(( $(date +%s) - START ))s /ready=$CODE"
  sleep 5
done

echo
echo "== 验证：DevLake API（注意路由在根路径，不在 /api/*）=="
for p in /ping /ready /health /version /blueprints /pipelines; do
  printf '%-14s %s  %s\n' "$p" \
    "$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://localhost:8080$p)" \
    "$(curl -s --max-time 5 http://localhost:8080$p | head -c 120)"
done
printf '%-14s %s  (对照组：/api/* 是 404)\n' "/api/blueprints" \
  "$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://localhost:8080/api/blueprints)"

echo
echo "== 验证：Config UI :4000 与 Grafana :3002 =="
echo "config-ui HTTP $(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://localhost:4000/)"
echo "grafana /api/health: $(curl -s --max-time 5 http://localhost:3002/api/health | tr -d '\n')"
echo "Grafana 里的 DORA 看板数量: $(curl -s --max-time 5 'http://localhost:3002/api/search?query=DORA' | grep -o '"title"' | wc -l)"
echo
echo "== 容器与内存 =="
docker compose ps
docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.MemPerc}}'
free -m | head -2
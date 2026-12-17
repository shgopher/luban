#!/usr/bin/env bash
# 一键跑通生产版：织网（录快照）→ 门面 100% 旧系统 → 50% 灰度 → 100% 新系统 → 棘轮门禁。
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

docker rm -f luban589-legacy luban589-modern luban589-edge >/dev/null 2>&1 || true
docker network rm "$NET" >/dev/null 2>&1 || true

echo "== 0. 环境 =="
docker --version
docker images --format '{{.Repository}}:{{.Tag}} {{.ID}}' | grep -E '^(golang:1.27.1-bookworm|nginx:1.27-alpine) ' | cut -c1-55 | sort

echo
echo "== 1. 构建旧/新服务镜像（运行层都是 scratch 空镜像） =="
docker build -q -t luban589-legacy:1.0 legacy
docker build -q -t luban589-modern:1.0 modern
docker images --format '{{.Repository}}:{{.Tag}} {{.Size}}' | grep luban589 | sort

echo
echo "== 2. 起网络 + 旧系统 + 新系统 + nginx 门面（v1：100% 走旧系统） =="
docker network create "$NET" >/dev/null
docker run -d --name luban589-legacy --network "$NET" luban589-legacy:1.0 >/dev/null
docker run -d --name luban589-modern --network "$NET" luban589-modern:1.0 >/dev/null
cp nginx/v1-100-legacy.conf nginx/nginx.conf
docker run -d --name luban589-edge --network "$NET" -p 18089:8080 \
  -v "$PWD/nginx:/etc/nginx:ro" "$NGINX_IMAGE" >/dev/null
for i in $(seq 1 30); do
  curl -sf "http://127.0.0.1:18089/price?amount=5000&vip=false&req=warm" >/dev/null && break
  sleep 0.3
done
docker ps --format '{{.Names}}  {{.Image}}  {{.Status}}' | grep luban589 | sort

echo
echo "== 3. 织网：从旧系统原样录 12 条黄金快照 =="
bash record.sh

echo
echo "== 4. 织网核对：门面 100% 旧系统，回放 12 条快照 =="
replay -mode check -target http://luban589-edge:8080 -golden /work/golden.jsonl

echo
echo "== 5. 绞杀者灰度：门面切 50% 流量到新系统（reload，不停机） =="
set_edge v2-50-canary.conf
replay -mode check -target http://luban589-edge:8080 -golden /work/golden.jsonl

echo
echo "== 6. 绞杀者收尾：门面切 100% 新系统 =="
set_edge v3-100-modern.conf
replay -mode check -target http://luban589-edge:8080 -golden /work/golden.jsonl

echo
echo "== 7. 棘轮门禁：覆盖率只许升不许降 =="
bash ratchet.sh

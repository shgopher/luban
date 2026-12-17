#!/usr/bin/env bash
# 用法：在远程 Ubuntu 服务器上执行 ./run.sh /root/luban571
set -uo pipefail

ROOT="${1:-/root/luban571}"
RAW="$ROOT/raw"
NET="luban571-net"
NAME="luban571-target"

mkdir -p "$RAW"
chmod -R a+rX "$ROOT/production" "$RAW"
chmod 777 "$RAW"

# 1. 构建被压服务（Go 1.27.1）
docker run --rm -v "$ROOT:/w" -v "$ROOT/gocache:/root/.cache/go-build" \
  -w /w/production golang:1.27.1-bookworm \
  sh -c 'gofmt -l target.go; CGO_ENABLED=0 go build -o target target.go'

# 2. 启动被压服务：4 个服务位、每个请求 100ms、最多排队 300ms
docker network create "$NET" >/dev/null 2>&1 || true
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" --network "$NET" \
  -v "$ROOT/production:/app:ro" debian:12-slim \
  /app/target -latency 100ms -slots 4 -max-wait 300ms >/dev/null
sleep 1
docker logs "$NAME" > "$RAW/production-env-target.txt" 2>&1

# 3. 四个 k6 v0.57.0 场景：闭环成功、开环失败、VU 不足、停手线中止
for f in closed open starve stopline; do
  docker run --rm --network "$NET" -v "$ROOT/production:/scripts:ro" -w /scripts \
    grafana/k6:0.57.0 run --no-color --quiet "$f.js" \
    > "$RAW/production-$f.txt" 2>&1
  echo "$f exit=$?"
done

# 4. 可退的 dry-run：只校验脚本，不发请求
docker run --rm --network "$NET" -v "$ROOT/production:/scripts:ro" -w /scripts \
  grafana/k6:0.57.0 inspect closed.js > "$RAW/production-inspect.txt" 2>&1
echo "inspect exit=$?"
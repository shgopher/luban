#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
RAW="$ROOT/raw/remote-20261216.txt"
NET="luban11-net-20261216"
NAME="luban11-server-20261216"
IMAGE="luban11-server:20261216"
STARTED=0

: > "$RAW"
log() { printf '%s\n' "$*" | tee -a "$RAW"; }

cleanup() {
  if [ "$STARTED" = "1" ]; then
    docker stop "$NAME" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

log "# 环境"
log "date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
log "os=$(. /etc/os-release && printf '%s %s' "$ID" "$VERSION_ID") arch=$(uname -m)"
log "docker_server=$(docker version --format '{{.Server.Version}}')"

docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
log "network=$NET（新建或复用，未删任何既有对象）"
log "build_image=$IMAGE"
docker build -q -t "$IMAGE" "$ROOT/prod" >/dev/null

if docker ps -a --format '{{.Names}}' | grep -qx "$NAME"; then
  log "container $NAME 已存在，退出以免覆盖既有对象"
  exit 1
fi
docker run -d --rm --name "$NAME" --network "$NET" \
  -e ADDR=:18081 -e BASE_MS=5 -e SLOW_MS=300 -e SLOW_ABOVE=20 \
  "$IMAGE" >/dev/null
STARTED=1
log "server_container=$NAME started"

for _ in 1 2 3 4 5 6 7 8 9 10; do
  if docker exec "$NAME" wget -q -O /dev/null http://127.0.0.1:18081/health; then
    break
  fi
  sleep 1
done
log "readiness=$(docker exec "$NAME" wget -qO- http://127.0.0.1:18081/health)"

run_case() {
  local label="$1"
  shift
  log ""
  log "===== $label ====="
  set +e
  docker run --rm --network "$NET" -v "$ROOT/prod:/work:ro" -w /work \
    -e URL="http://$NAME:18081/health" "$@" \
    grafana/k6:0.57.0 run nfr.js 2>&1 | tee -a "$RAW"
  local rc=${PIPESTATUS[0]}
  set -e
  log "EXIT=$rc"
}

run_case "A 低负载 1 VU：阈值通过，但不足以证明 100 并发目标" \
  -e VUS=1 -e DURATION=5s -e P99_LIMIT_MS=200
run_case "B 目标负载 100 VU，阈值 200ms：真实失败路径" \
  -e VUS=100 -e DURATION=10s -e P99_LIMIT_MS=200
run_case "C 阈值放宽到 400ms 仍失败：不能靠拍脑袋改数字" \
  -e VUS=100 -e DURATION=10s -e P99_LIMIT_MS=400
run_case "D 可退：同样 100 VU，把阈值放宽到 800ms（仅演示命令，实际需评审留痕）" \
  -e VUS=100 -e DURATION=10s -e P99_LIMIT_MS=800

log ""
log "raw_sha1=$(shasum -a 1 "$RAW" | awk '{print $1}')"

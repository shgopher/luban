#!/usr/bin/env bash
# 63.1 生产版实跑脚本：在远程 Ubuntu + Docker 上跑「Redis 7 + 精排特征服务 + 推荐在线服务」。
# 只创建/清理 luban631-* 前缀的网络、容器与镜像，不碰宿主机上既有资源。
# 用法：在 prod/ 目录下 bash run-remote.sh
set -uo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"
NET=luban631-net
IMG=luban631-app:1.0
REC=luban631-rec
FEAT=luban631-feature
REDIS=luban631-redis
HOST_PORT=${HOST_PORT:-18080}
REDIS_IMAGE=${REDIS_IMAGE:-redis:7-alpine}
BASE="http://127.0.0.1:$HOST_PORT"

section() { printf '\n===== %s =====\n' "$*"; }
pretty_json() {
  python3 -c 'import json,sys; print(json.dumps(json.load(sys.stdin), ensure_ascii=False, indent=2))'
}
short_json() {
  python3 -c 'import json,sys; d=json.load(sys.stdin); print("degraded=%s mode=%s reason=%s fallback_source=%s items=%d elapsed_ms=%.1f" % (d.get("degraded"), d.get("mode"), d.get("reason","-"), d.get("fallback_source","-"), len(d.get("items",[])), d.get("elapsed_ms",0)))'
}

cleanup() {
  docker rm -f "$REC" "$FEAT" "$REDIS" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  docker rmi "$IMG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

section "00 env"
uname -a
echo "cpus=$( (nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null) | tr -d "\r")"
(free -m 2>/dev/null || vm_stat 2>/dev/null) | head -3
uptime
docker version --format 'docker={{.Server.Version}}'
docker images --format '{{.Repository}}:{{.Tag}}' | grep -E '^(golang:1\.27\.1-bookworm|redis:7)' | sort -u
printf 'redis_image_version=%s\n' "$(docker run --rm "$REDIS_IMAGE" redis-server --version | tr -d '\r')"
printf 'redis_image=%s\n' "$REDIS_IMAGE"
echo "existing_luban631=$(docker ps -a --format '{{.Names}}' | grep '^luban631-' | tr '\n' ' ')"

section "01 build image"
DOCKER_BUILDKIT=1 docker build -t "$IMG" "$DIR" 2>&1
docker image ls "$IMG" --format 'image={{.Repository}}:{{.Tag}} size={{.Size}} id={{.ID}}'

section "02 redis + seed"
docker network create "$NET" >/dev/null
docker run -d --name "$REDIS" --network "$NET" "$REDIS_IMAGE" >/dev/null
for _ in $(seq 1 50); do docker exec "$REDIS" redis-cli ping 2>/dev/null | grep -q PONG && break; sleep 0.2; done
echo "redis_ping=$(docker exec "$REDIS" redis-cli ping | tr -d '\r')"
docker run --rm --network "$NET" -e REDIS_ADDR="$REDIS:6379" "$IMG" /app/seed
echo "dbsize=$(docker exec "$REDIS" redis-cli DBSIZE | tr -d '\r') hot=$(docker exec "$REDIS" redis-cli ZCARD rec:hot | tr -d '\r') fresh=$(docker exec "$REDIS" redis-cli LLEN rec:fresh | tr -d '\r') tag_digital=$(docker exec "$REDIS" redis-cli SCARD rec:tag:数码 | tr -d '\r') mode=$(docker exec "$REDIS" redis-cli GET rec:cfg:mode | tr -d '\r')"

section "03 start feature + rec"
docker run -d --name "$FEAT" --network "$NET" -e REDIS_ADDR="$REDIS:6379" "$IMG" /app/feature >/dev/null
docker run -d --name "$REC" --network "$NET" -p "127.0.0.1:$HOST_PORT:8080" \
  -e REDIS_ADDR="$REDIS:6379" -e FEATURE_URL="http://$FEAT:8081/score" \
  -e BUDGET_MS=140 -e RESERVE_MS=20 -e RECALL_TIMEOUT_MS=25 -e FINE_TIMEOUT_MS=35 \
  "$IMG" /app/rec >/dev/null
for _ in $(seq 1 100); do curl -fsS "$BASE/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
echo "rec_health=$(curl -fsS "$BASE/healthz")"
echo "--- feature log"; docker logs "$FEAT" 2>&1
echo "--- rec log"; docker logs "$REC" 2>&1

section "04 normal single request"
curl -sS "$BASE/recommend?uid=u1" | pretty_json
echo "--- rec log tail"; docker logs "$REC" 2>&1 | tail -1

section "05 normal bench n=100 c=2 (先 warmup 20 个请求把连接池热起来)"
docker run --rm --network "$NET" "$IMG" /app/bench -url "http://$REC:8080/recommend?uid=u1" -n 20 -c 2
docker run --rm --network "$NET" "$IMG" /app/bench -url "http://$REC:8080/recommend?uid=u1" -n 100 -c 2

section "06 failure A: feature service delayed 300ms (fine timeout 35ms)"
docker rm -f "$FEAT" >/dev/null
docker run -d --name "$FEAT" --network "$NET" -e REDIS_ADDR="$REDIS:6379" -e FAULT_DELAY_MS=300 "$IMG" /app/feature >/dev/null
sleep 0.5
curl -sS "$BASE/recommend?uid=u1" | pretty_json
docker run --rm --network "$NET" "$IMG" /app/bench -url "http://$REC:8080/recommend?uid=u1" -n 40 -c 2
echo "--- rec log tail"; docker logs "$REC" 2>&1 | tail -2
echo "--- feature log"; docker logs "$FEAT" 2>&1

section "07 recover: feature back to normal"
docker rm -f "$FEAT" >/dev/null
docker run -d --name "$FEAT" --network "$NET" -e REDIS_ADDR="$REDIS:6379" "$IMG" /app/feature >/dev/null
sleep 0.5
curl -sS "$BASE/recommend?uid=u1" | short_json

section "08 failure B: redis stopped (recall + fallback redis both fail -> memory snapshot)"
docker stop "$REDIS" >/dev/null
sleep 0.3
curl -sS "$BASE/recommend?uid=u1" | pretty_json
docker run --rm --network "$NET" "$IMG" /app/bench -url "http://$REC:8080/recommend?uid=u1" -n 20 -c 2
echo "--- rec log tail"; docker logs "$REC" 2>&1 | tail -2

section "09 recover: redis started"
docker start "$REDIS" >/dev/null
for _ in $(seq 1 50); do docker exec "$REDIS" redis-cli ping 2>/dev/null | grep -q PONG && break; sleep 0.2; done
if [ "$(docker exec "$REDIS" redis-cli DBSIZE | tr -d '\r')" = "0" ]; then
  echo "redis restarted empty -> reseed"
  docker run --rm --network "$NET" -e REDIS_ADDR="$REDIS:6379" "$IMG" /app/seed
fi
echo "first request after redis restart (pool has stale connections):"
curl -sS "$BASE/recommend?uid=u1" | short_json
echo "second request after redis restart:"
curl -sS "$BASE/recommend?uid=u1" | short_json

section "10 rollback switch: rec:cfg:mode=hot_only"
docker exec "$REDIS" redis-cli SET rec:cfg:mode hot_only >/dev/null
curl -sS "$BASE/recommend?uid=u1" | pretty_json
docker run --rm --network "$NET" "$IMG" /app/bench -url "http://$REC:8080/recommend?uid=u1" -n 20 -c 2
echo "--- rec log tail"; docker logs "$REC" 2>&1 | tail -1

section "11 rollback: rec:cfg:mode=full"
docker exec "$REDIS" redis-cli SET rec:cfg:mode full >/dev/null
curl -sS "$BASE/recommend?uid=u1" | short_json
echo "--- rec log tail"; docker logs "$REC" 2>&1 | tail -1

section "12 cleanup"
cleanup
echo "containers_left=$(docker ps -a --format '{{.Names}}' | grep '^luban631-' | wc -l)"
echo "networks_left=$(docker network ls --format '{{.Name}}' | grep '^luban631-' | wc -l)"
echo "images_left=$(docker images --format '{{.Repository}}:{{.Tag}}' | grep '^luban631-' | wc -l)"
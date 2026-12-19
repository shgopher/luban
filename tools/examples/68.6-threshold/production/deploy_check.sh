#!/usr/bin/env bash
# 68.6 生产版验证脚本：需要宿主机有 docker 与 curl。
# 创建 luban686-net / luban686-redis / luban686-app，退出时由 trap 清理。
set -euo pipefail
cd "$(dirname "$0")/.."

GO_IMAGE="${GO_IMAGE:-golang:1.27.1-bookworm}"
REDIS_IMAGE="${REDIS_IMAGE:-redis:7.4.12-alpine}"
NET=luban686-net
REDIS=luban686-redis
APP=luban686-app
PORT="${PORT:-18086}"

cleanup() {
  docker rm -f "$APP" >/dev/null 2>&1 || true
  docker rm -f "$REDIS" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker rm -f "$APP" "$REDIS" >/dev/null 2>&1 || true
docker network rm "$NET" >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null

echo "== 0. 构建生产版二进制（${GO_IMAGE}，CGO_ENABLED=0）=="
GOCACHE_DIR="${GOCACHE_DIR:-${TMPDIR:-/tmp}/luban686-gocache}"
mkdir -p "$GOCACHE_DIR"
docker run --rm --network none -v "$PWD":/w -v "$GOCACHE_DIR":/cache \
  -e GOCACHE=/cache -e CGO_ENABLED=0 -w /w "$GO_IMAGE" \
  sh -c 'GO111MODULE=on go build -o production/riskd ./production && echo build ok'

echo "== 1. 启动 $REDIS_IMAGE =="
docker run -d --name "$REDIS" --network "$NET" --rm \
  "$REDIS_IMAGE" redis-server --appendonly no --save "" >/dev/null
for _ in $(seq 1 30); do
  docker exec "$REDIS" redis-cli ping >/dev/null 2>&1 && break
  sleep 0.2
done
echo -n "redis ping: "
docker exec "$REDIS" redis-cli ping

echo "== 2. 写入版本化阈值配置（v1=0.633 基准，v2=0.900 待灰度）=="
docker exec "$REDIS" redis-cli SET risk:threshold:v1 '{"version":"v1","threshold":0.633,"cfp":20,"cfn":300}'
docker exec "$REDIS" redis-cli SET risk:threshold:v2 '{"version":"v2","threshold":0.900,"cfp":20,"cfn":300}'
docker exec "$REDIS" redis-cli SET risk:threshold:active v1
docker exec "$REDIS" redis-cli RPUSH risk:threshold:audit "init v1 threshold=0.633 cfp=20 cfn=300"

echo "== 3. 启动决策服务（${GO_IMAGE} 运行二进制，127.0.0.1:${PORT}->8080）=="
docker run -d --rm --name "$APP" --network "$NET" -p "127.0.0.1:${PORT}:8080" \
  -v "$PWD/production":/app -w /app "$GO_IMAGE" ./riskd -redis "$REDIS:6379" >/dev/null
for _ in $(seq 1 50); do
  curl -sf "http://127.0.0.1:${PORT}/batch" >/dev/null 2>&1 && break
  sleep 0.2
done

echo "== 4. 基线 v1：/batch 与 /decide =="
curl -s "http://127.0.0.1:${PORT}/batch"
echo
curl -s "http://127.0.0.1:${PORT}/decide?score=0.62"
echo
curl -s "http://127.0.0.1:${PORT}/decide?score=0.80"
echo

echo "== 5. 失败路径 1：非法阈值 v3（threshold=1.7）被拒，沿用 last-good =="
docker exec "$REDIS" redis-cli SET risk:threshold:v3 '{"version":"v3","threshold":1.700,"cfp":20,"cfn":300}' >/dev/null
docker exec "$REDIS" redis-cli SET risk:threshold:active v3 >/dev/null
curl -s "http://127.0.0.1:${PORT}/batch"
echo

echo "== 6. 灰度发布 v2（threshold=0.900）：成本从 360 涨到 600 =="
docker exec "$REDIS" redis-cli SET risk:threshold:active v2 >/dev/null
docker exec "$REDIS" redis-cli RPUSH risk:threshold:audit "gray v2 threshold=0.900" >/dev/null
curl -s "http://127.0.0.1:${PORT}/batch"
echo

echo "== 7. 可退（回滚）：一条 SET 把 active 切回 v1，下一个请求恢复 =="
docker exec "$REDIS" redis-cli SET risk:threshold:active v1 >/dev/null
docker exec "$REDIS" redis-cli RPUSH risk:threshold:audit "rollback active=v1" >/dev/null
curl -s "http://127.0.0.1:${PORT}/batch"
echo
echo "-- 审计记录 --"
docker exec "$REDIS" redis-cli LRANGE risk:threshold:audit 0 -1

echo "== 8. 失败路径 2：Redis 停掉后，服务用内存 last-good 继续决策 =="
docker stop -t 1 "$REDIS" >/dev/null
curl -s "http://127.0.0.1:${PORT}/batch"
echo
curl -s "http://127.0.0.1:${PORT}/decide?score=0.62"
echo

echo "== 9. 服务日志（非法配置告警） =="
docker logs "$APP" 2>&1 | tail -n 8
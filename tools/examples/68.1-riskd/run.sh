#!/usr/bin/env bash
# 68.1 生产版：在 Docker 中跑通 Redis 8.10.2 + Go 决策服务（正常 / 模型超时 / Redis 不可用 / 可退）
# 用法：先在 Linux 上 go build -o riskd .，再执行 ./run.sh；或指定 RISKD_BIN=/path/to/riskd。
set -euo pipefail
cd "$(dirname "$0")"
BIN="${RISKD_BIN:-./riskd}"
PORT="${PORT:-18081}"

cleanup() {
  docker rm -f luban681-riskd luban681-redis >/dev/null 2>&1 || true
  docker network rm luban681-net >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup

docker network create luban681-net >/dev/null
docker run -d --name luban681-redis --network luban681-net --network-alias redis \
  redis:8.10.2 redis-server --save "" --appendonly no >/dev/null
for _ in $(seq 1 50); do
  docker exec luban681-redis redis-cli ping >/dev/null 2>&1 && break
  sleep 0.1
done

ABS_BIN=$(cd "$(dirname "$BIN")" && pwd)/$(basename "$BIN")
docker run -d --name luban681-riskd --network luban681-net \
  -e REDIS_ADDR=redis:6379 -p "127.0.0.1:${PORT}:8081" -v "${ABS_BIN}:/app/riskd:ro" -w /app \
  alpine:3.20 /app/riskd >/dev/null
for _ in $(seq 1 50); do
  curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1 && break
  sleep 0.1
done

R() { docker exec luban681-redis redis-cli "$@"; }
D() { curl -sS "http://127.0.0.1:${PORT}/decide?$1"; }

echo "=== 00 环境 ==="
echo -n "redis_version="; R INFO server | tr -d '\r' | awk -F: '/^redis_version:/{print $2}'
docker images --format '{{.Repository}}:{{.Tag}}' | grep -E '^redis:8\.10\.2$|^alpine:3\.20$' | sort

echo
echo "=== 01 正常决策（model_delay_ms=25，switch=normal） ==="
R FLUSHALL >/dev/null
R SADD risk:list:black u_black_1 d_black_1 >/dev/null
R SET risk:cfg:model_delay_ms 25 >/dev/null
R SET risk:switch:pay normal >/dev/null

echo "[pay amount=680 user=u_good device=d_good]"
D "point=pay&user=u_good&device=d_good&amount=680"
echo "[pay amount=680 user=u_black_1 device=d_good]"
D "point=pay&user=u_black_1&device=d_good&amount=680"
echo "[login user=u_good device=d_good]"
D "point=login&user=u_good&device=d_good"
echo "[pay amount=6800 user=u_rich device=d_new（规则 R2 + 模型高分）]"
D "point=pay&user=u_rich&device=d_new&amount=6800"
echo "[coupon user=u_coupon 连续 3 次（限 2 次）]"
D "point=coupon&user=u_coupon&device=d_good"
D "point=coupon&user=u_coupon&device=d_good"
D "point=coupon&user=u_coupon&device=d_good"

echo
echo "=== 02 最小决策日志（Redis risk:log:decision） ==="
R LRANGE risk:log:decision 0 1

echo
echo "=== 03 失败路径 1：模型劣化 250ms（> 60ms deadline） ==="
R SET risk:cfg:model_delay_ms 250 >/dev/null
D "point=pay&user=u_timeout&device=d_new&amount=6800"
R SET risk:cfg:model_delay_ms 25 >/dev/null

echo
echo "=== 04 失败路径 2：Redis 暂停响应（CLIENT PAUSE 3000） ==="
R CLIENT PAUSE 3000 >/dev/null
echo "[login（fail-open 放行 + 告警）]"
D "point=login&user=u_good&device=d_good"
echo "[pay amount=6800（大额转人工复核）]"
D "point=pay&user=u_rich&device=d_new&amount=6800"
echo "[pay amount=680（小额放行）]"
D "point=pay&user=u_good&device=d_good&amount=680"
echo "[coupon（fail-close 拒绝）]"
D "point=coupon&user=u_coupon&device=d_good"
sleep 4
R PING >/dev/null

echo
echo "=== 05 可退：开关 degrade / dryrun / normal ==="
R SET risk:switch:pay degrade >/dev/null
echo "[switch=degrade：跳过模型，规则直出]"
D "point=pay&user=u_rich&device=d_new&amount=6800"
R SET risk:switch:pay dryrun >/dev/null
echo "[switch=dryrun：只记录 WouldBe=review，实际仍放行]"
D "point=pay&user=u_rich&device=d_new&amount=6800"
R SET risk:switch:pay normal >/dev/null
echo "[switch=normal：恢复模型打分]"
D "point=pay&user=u_rich&device=d_new&amount=6800"
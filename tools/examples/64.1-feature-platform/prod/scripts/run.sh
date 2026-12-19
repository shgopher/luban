#!/usr/bin/env bash
# 在远程 Ubuntu + Docker 上完整复跑 64.1 生产版（Feast 0.40.0 + Redis 7.4.12）。
# 用法：
#   FEAST_VENV_HOST=/root/luban641-20261218/venv bash scripts/run.sh
# 前置：venv 里已安装 feast==0.40.0 redis pandas pyarrow==17.0.0 numpy==1.26.4，
#       并已把 venv/bin/feast 的 shebang 改成 #!/venv/bin/python。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VENV_HOST="${FEAST_VENV_HOST:?set FEAST_VENV_HOST to the host path of the python venv}"

docker network create luban641-net 2>/dev/null || true
docker rm -f luban641-redis 2>/dev/null || true
docker run -d --rm --name luban641-redis --network luban641-net --memory 256m \
  redis:7.4.12-alpine redis-server --save "" --appendonly no \
  --maxmemory 128mb --maxmemory-policy volatile-lru >/dev/null
docker exec luban641-redis redis-cli INFO server | grep -E '^(redis_version|os|tcp_port):'

run_in() {
  docker run --rm --network luban641-net \
    -v "$ROOT/feature_repo":/work -w /work \
    -v "$ROOT/scripts":/scripts \
    -v "$VENV_HOST":/venv \
    python:3.11-slim "$@"
}

rm -f "$ROOT/feature_repo/data/registry.db" "$ROOT/feature_repo/data/user_level.parquet"
docker exec luban641-redis redis-cli FLUSHDB >/dev/null

echo "=== 0. 版本与离线数据 ==="
run_in /venv/bin/feast version
run_in /venv/bin/python /scripts/prepare_data.py

echo "=== 1. feast apply ==="
run_in /venv/bin/feast apply
run_in /venv/bin/feast entities list
run_in /venv/bin/feast feature-views list

echo "=== 2. 历史拼接 / 物化 / 在线读取 / 失败路径 / 回滚 ==="
run_in /venv/bin/python /scripts/demo.py

echo "=== 3. Redis 现场（验证后清理前）==="
docker exec luban641-redis redis-cli DBSIZE
docker exec luban641-redis redis-cli EVAL "local out={} for _,k in ipairs(redis.call('keys','*')) do table.insert(out, tostring(redis.call('ttl',k))) end return out" 0
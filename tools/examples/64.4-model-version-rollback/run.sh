#!/usr/bin/env bash
# 64.4 模型版本与回滚：原理版 + 生产版一键复现（只需 Docker）。
# 只创建 luban644-* 容器/镜像；跑完用 ./teardown.sh 清理。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
WORK="${WORK:-/tmp/luban644-work}"
RAW="$ROOT/raw"
IMAGE="luban644-py:1.0"
GO_IMAGE="golang:1.27.1-bookworm"

mkdir -p "$WORK" "$RAW"
docker ps -aq --filter name=luban644- | xargs -r docker rm -f >/dev/null 2>&1 || true

{
  echo "\$ docker run --rm -v principle:/work -w /work $GO_IMAGE go run main.go"
  docker run --rm -v "$ROOT/principle":/work -w /work "$GO_IMAGE" bash -c 'go version; go run main.go'
} 2>&1 | tee "$RAW/principle-raw.txt"

docker build -q -t "$IMAGE" "$ROOT/prod" >/dev/null
echo "built $IMAGE"

{
  echo "### 1) 注册版本、设置别名、失败路径、模拟误发布"
  rm -rf "$WORK/mlruns" "$WORK/data"
  docker run --rm -v "$WORK":/work -v "$ROOT/prod":/app -w /app "$IMAGE" python /app/mlflow_registry.py
  echo
  echo "### 2) 可退：独立命令把 stable 指回 v2"
  docker run --rm -v "$WORK":/work -v "$ROOT/prod":/app -w /app "$IMAGE" python /app/rollback.py churn stable 2
  echo
  echo "### 3) 回滚后校验：按别名加载并打分"
  docker run --rm -v "$WORK":/work -v "$ROOT/prod":/app -w /app "$IMAGE" python /app/check_alias.py churn stable
} 2>&1 | tee "$RAW/prod-mlflow.txt"

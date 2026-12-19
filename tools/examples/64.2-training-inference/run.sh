#!/usr/bin/env bash
# 64.2 训练与推理架构：原理版 + 生产版一键复现（只需 Docker）
# 只创建 luban642-* 容器；不碰机器上其它容器。运行前先把 WORK 设成可删目录。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
WORK="${WORK:-/tmp/luban642-work}"
RAW="$ROOT/raw"
IMAGE="luban642-py:1.0"
NAME="luban642"
GO_IMAGE="golang:1.27.1-bookworm"

mkdir -p "$WORK/models" "$RAW"
cp "$ROOT/prod/models/"*.json "$WORK/models/"
# 先清掉上一轮遗留的本节容器（只匹配 luban642-*）
docker ps -aq --filter name=luban642- | xargs -r docker rm -f >/dev/null 2>&1 || true

wait_ready() {
  local port=$1
  for _ in $(seq 1 40); do
    [ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$port/livez" || true)" = "200" ] && return 0
    sleep 1
  done
  echo "service on port $port not ready" >&2
  return 1
}

serve() {
  local name=$1 port=$2
  shift 2
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker run -d --name "$name" "$@" \
    -p "127.0.0.1:$port:3000" -v "$WORK":/work -v "$ROOT/prod":/app "$IMAGE" \
    bash -lc "cd /app && bentoml serve service:ChurnService --host 0.0.0.0 --port 3000" >/dev/null
  wait_ready "$port"
}

# ---------- 1. 原理版：三段 Go 程序，不依赖任何服务 ----------
{
  echo "\$ docker run --rm -v principle:/work -w /work $GO_IMAGE go run ..."
  docker run --rm -v "$ROOT/principle":/work -w /work "$GO_IMAGE" bash -c '
    go version
    for d in batch repro skew; do
      echo
      echo "---- $d"
      (cd "$d" && go run main.go)
    done'
} | tee "$RAW/principle-raw.txt"

# ---------- 2. 生产版镜像 ----------
docker build -q -t "$IMAGE" "$ROOT/prod" >/dev/null
echo "built $IMAGE"

# ---------- 3. 生产版一：MLflow 记录训练 ----------
{
  echo "\$ docker run --rm -v $WORK:/work -v prod:/app -w /app $IMAGE python /app/mlflow_train.py"
  rm -rf "$WORK/mlruns" "$WORK/data" "$WORK/models"/model_*.pkl
  docker run --rm -v "$WORK":/work -v "$ROOT/prod":/app -w /app "$IMAGE" python /app/mlflow_train.py
} 2>&1 | tee "$RAW/prod-mlflow.txt"

# ---------- 4. 生产版二：BentoML ----------
{
  echo "### 4.1 开启动态批处理：MAX_BATCH=16 MAX_LATENCY_MS=200"
  serve "${NAME}-bento" 33000 -e MODEL_TAG=v1 -e BATCHABLE=1 -e MAX_BATCH=16 -e MAX_LATENCY_MS=200
  echo "--- 单条请求（curl）:"
  for _ in 1 2 3; do
    curl -s -w "\nHTTP %{http_code} time_total=%{time_total}s\n" \
      -X POST http://127.0.0.1:33000/predict -H "Content-Type: application/json" \
      -d '{"samples": [[25, 10]]}'
  done
  echo "--- 压测（80 个请求，并发 4/8/16）:"
  for c in 4 8 16; do
    docker run --rm --network host -v "$ROOT/prod":/app "$IMAGE" python /app/bench.py --base http://127.0.0.1:33000 --n 80 --concurrency "$c"
    sleep 1
  done
  echo "--- 服务端实际批大小（docker logs）:"
  docker logs "${NAME}-bento" 2>&1 | grep "\[batch\]" | sort | uniq -c

  echo
  echo "### 4.2 对照组：关掉批处理（BATCHABLE=0）"
  serve "${NAME}-bento-off" 33001 -e MODEL_TAG=v1 -e BATCHABLE=0
  for c in 4 8 16; do
    docker run --rm --network host -v "$ROOT/prod":/app "$IMAGE" python /app/bench.py --base http://127.0.0.1:33001 --n 80 --concurrency "$c"
    sleep 1
  done

  echo
  echo "### 4.3 失败路径一：输入少一列（没有 schema 校验）"
  curl -s -w "\nHTTP %{http_code}\n" -X POST http://127.0.0.1:33000/predict \
    -H "Content-Type: application/json" -d '{"samples": [[25]]}'
  docker logs "${NAME}-bento" 2>&1 | grep -E "ValueError: matmul" | tail -1

  echo
  echo "### 4.4 失败路径二：MAX_LATENCY_MS=20 小于模型耗时 20ms → 503 过载"
  serve "${NAME}-bento-over" 33002 -e MODEL_TAG=v1 -e MAX_BATCH=16 -e MAX_LATENCY_MS=20
  docker run --rm --network host -v "$ROOT/prod":/app "$IMAGE" python /app/bench.py --base http://127.0.0.1:33002 --n 40 --concurrency 4
  docker logs "${NAME}-bento-over" 2>&1 | grep -m1 "ServiceUnavailable: process is overloaded"

  echo
  echo "### 4.5 失败路径三：模型 tag 打错（MODEL_TAG=v9）"
  docker rm -f "${NAME}-bento-bad" >/dev/null 2>&1 || true
  docker run --name "${NAME}-bento-bad" -e MODEL_TAG=v9 -v "$WORK":/work -v "$ROOT/prod":/app "$IMAGE" \
    bash -lc "cd /app && timeout 20 bentoml serve service:ChurnService --host 0.0.0.0 --port 3000" 2>&1 | tail -4 || true
  docker rm -f "${NAME}-bento-bad" >/dev/null 2>&1 || true

  echo
  echo "### 4.6 可退：v2 上线后切回 v1"
  serve "${NAME}-bento-v2" 33003 -e MODEL_TAG=v2 -e BATCHABLE=1
  curl -s -w "\nHTTP %{http_code}\n" -X POST http://127.0.0.1:33003/predict -H "Content-Type: application/json" -d '{"samples": [[25, 10]]}'
  echo "切回 MODEL_TAG=v1："
  docker rm -f "${NAME}-bento-v2" >/dev/null 2>&1 || true
  serve "${NAME}-bento-v1" 33003 -e MODEL_TAG=v1 -e BATCHABLE=1
  curl -s -w "\nHTTP %{http_code}\n" -X POST http://127.0.0.1:33003/predict -H "Content-Type: application/json" -d '{"samples": [[25, 10]]}'
} 2>&1 | tee "$RAW/prod-bentoml.txt"

echo "done. 用 ./teardown.sh 清理容器、镜像与 $WORK"

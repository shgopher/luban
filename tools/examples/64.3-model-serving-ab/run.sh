#!/usr/bin/env bash
# 64.3 一键复现：原理版 Go 程序 + Envoy 1.33.0 与双版本 Go 模型服务。
# 所有输出会同时打印到终端并写入 raw/ 下对应文件。
set -euo pipefail
ROOT=$(cd "$(dirname "$0")" && pwd)
NET=luban643-net
GOIMG=golang:1.27.1-bookworm
ENVOYIMG=envoyproxy/envoy:v1.33.0
BASEIMG=alpine:3.20
mkdir -p "$ROOT/raw" "$ROOT/bin"
chmod -R a+rX "$ROOT/prod" "$ROOT/bin" 2>/dev/null || true

cleanup_containers() {
  docker rm -f luban643-v1 luban643-v2 luban643-envoy >/dev/null 2>&1 || true
}
trap cleanup_containers EXIT

cleanup_containers
docker network rm "$NET" >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null

start_envoy() {
  local cfg=$1
  docker rm -f luban643-envoy >/dev/null 2>&1 || true
  docker run -d --name luban643-envoy --network "$NET" -p 10000:10000 \
    -v "$ROOT/prod/$cfg:/etc/envoy/envoy.yaml:ro" \
    "$ENVOYIMG" -c /etc/envoy/envoy.yaml --log-level warn >/dev/null
  for _ in $(seq 1 30); do
    if "$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 1 2>/dev/null | grep -q 'status=map\[200:1\]'; then
      return 0
    fi
    sleep 0.5
  done
  echo "envoy not ready" >&2
  docker logs luban643-envoy >&2 || true
  return 1
}

echo "===== 1. 原理版：Go 1.27.1 延迟反馈演示 ====="
if [ -s "$ROOT/raw/principle-raw.txt" ] && grep -q "结论：" "$ROOT/raw/principle-raw.txt"; then
  cat "$ROOT/raw/principle-raw.txt"
else
  echo "===== 1. 原理版：Go 1.27.1 延迟反馈演示 =====" > "$ROOT/raw/principle-raw.txt"
  docker run --rm -v "$ROOT:/src" -v "$ROOT/.gocache:/root/.cache/go-build" -w /src "$GOIMG" \
    go run ./principle/delayed_feedback 2>&1 | tee -a "$ROOT/raw/principle-raw.txt"
fi

echo "===== 2. 构建生产版二进制（静态编译，无外部依赖）=====" | tee "$ROOT/raw/prod-envoy.txt"
if [ -x "$ROOT/bin/modelserver" ] && [ -x "$ROOT/bin/loadgen" ]; then
  echo "bin/modelserver 与 bin/loadgen 已存在，跳过编译（删掉 bin/ 可强制重建）" | tee -a "$ROOT/raw/prod-envoy.txt"
else
  docker run --rm -v "$ROOT:/src" -v "$ROOT/.gocache:/root/.cache/go-build" -w /src "$GOIMG" sh -c \
    'CGO_ENABLED=0 go build -o bin/modelserver ./prod/modelserver && CGO_ENABLED=0 go build -o bin/loadgen ./prod/loadgen' \
    2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"
fi
chmod -R a+rX "$ROOT/bin"

echo "===== 3. 启动 v1 / v2 两个模型服务 =====" | tee -a "$ROOT/raw/prod-envoy.txt"
docker run -d --name luban643-v1 --network "$NET" --network-alias model-v1 \
  -v "$ROOT/bin/modelserver:/app/modelserver:ro" -v "$ROOT/prod/models:/models:ro" \
  -e MODEL_NAME=v1 "$BASEIMG" /app/modelserver >/dev/null
docker run -d --name luban643-v2 --network "$NET" --network-alias model-v2 \
  -v "$ROOT/bin/modelserver:/app/modelserver:ro" -v "$ROOT/prod/models:/models:ro" \
  -e MODEL_NAME=v2 "$BASEIMG" /app/modelserver >/dev/null
sleep 1
docker ps --filter name=luban643- --format '{{.Names}} {{.Image}} {{.Status}}' \
  | tee -a "$ROOT/raw/prod-envoy.txt"

echo "===== 4. A/B 50/50：200 次请求 =====" | tee -a "$ROOT/raw/prod-envoy.txt"
start_envoy envoy-ab-50-50.yaml
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 200 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"

echo "===== 5. Canary 95/5：1000 次默认请求 + 定向 header =====" | tee -a "$ROOT/raw/prod-envoy.txt"
start_envoy envoy-canary-95-5.yaml
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 1000 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 20 -canary true 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 20 -canary false 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"

echo "===== 6. 失败路径一：模型版本写错 v9，启动即失败 =====" | tee -a "$ROOT/raw/prod-envoy.txt"
set +e
docker run --rm --name luban643-v9-bad --network "$NET" \
  -v "$ROOT/bin/modelserver:/app/modelserver:ro" -v "$ROOT/prod/models:/models:ro" \
  -e MODEL_NAME=v9 "$BASEIMG" /app/modelserver 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"
echo "exit_code=${PIPESTATUS[0]}" | tee -a "$ROOT/raw/prod-envoy.txt"
set -e

echo "===== 7. 失败路径二：v2 容器挂了，5% 流量开始 503，护栏越界触发回滚 =====" | tee -a "$ROOT/raw/prod-envoy.txt"
docker stop luban643-v2 >/dev/null
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 200 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"

echo "===== 8. 可退：切回 100% v1，再打 200 次请求 =====" | tee -a "$ROOT/raw/prod-envoy.txt"
ROOT="$ROOT" NET="$NET" bash "$ROOT/prod/rollback.sh" 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 200 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"
"$ROOT/bin/loadgen" -url http://127.0.0.1:10000/predict -n 20 -canary true 2>&1 | tee -a "$ROOT/raw/prod-envoy.txt"

echo "===== 9. 清理本轮容器与网络 =====" | tee "$ROOT/raw/teardown.txt"
cleanup_containers
docker network rm "$NET" >/dev/null 2>&1 || true
trap - EXIT
docker ps -a --filter name=luban643 --format '{{.Names}}' | tee -a "$ROOT/raw/teardown.txt"
docker network ls --filter name=luban643 --format '{{.Name}}' | tee -a "$ROOT/raw/teardown.txt"
echo "cleanup done" | tee -a "$ROOT/raw/teardown.txt"
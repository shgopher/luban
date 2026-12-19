#!/usr/bin/env bash
# 64.7 一键复现：原理版两段 Go + 生产版 llama.cpp server（CPU 推理）真实路径。
# 只创建名字以 luban647- 开头的容器/镜像，不碰机器上其它资源。
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$(pwd)
WORK=${WORK:-/tmp/luban647-work}
IMAGE=${IMAGE:-ghcr.io/ggml-org/llama.cpp:server-v1.2.0}
GO_IMAGE=${GO_IMAGE:-golang:1.27.1-bookworm}
MODEL=qwen2.5-0.5b-instruct-q4_k_m.gguf
MODEL_URL=https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q4_k_m.gguf
PORT=${PORT:-8064}

mkdir -p "$WORK/models" "$ROOT/raw"
# 先收掉上一轮可能残留的容器，避免占端口和内存。
docker rm -f luban647-llama luban647-missing >/dev/null 2>&1 || true
if [ ! -f "$WORK/models/$MODEL" ]; then
  echo "下载模型 $MODEL ..."
  curl -L --retry 3 -o "$WORK/models/$MODEL" "$MODEL_URL"
fi

# ---------- 原理版 ----------
{
  echo "== 环境 =="
  docker run --rm "$GO_IMAGE" go version
  echo
  echo "== 原理版一：因果自注意力 =="
  docker run --rm --network none -v "$ROOT/principle:/src:ro" -w /src/attention "$GO_IMAGE" \
    sh -c 'GO111MODULE=off go run main.go'
  echo
  echo "== 原理版二：KV Cache 与 decode 下界 =="
  docker run --rm --network none -v "$ROOT/principle:/src:ro" -w /src/kvcache "$GO_IMAGE" \
    sh -c 'GO111MODULE=off go run main.go'
} > "$ROOT/raw/principle-raw.txt" 2>&1
cat "$ROOT/raw/principle-raw.txt"

# 编译生产版客户端（一次编译，后面直接跑二进制）
docker run --rm -v "$ROOT/prod/client:/src:ro" -v "$WORK:/out" -w /src "$GO_IMAGE" \
  sh -c 'GO111MODULE=off CGO_ENABLED=0 go build -o /out/luban647-client main.go'

client() {
  docker run --rm --network host -v "$WORK:/out:ro" "$GO_IMAGE" \
    /out/luban647-client -url "http://127.0.0.1:${PORT}/v1/chat/completions" "$@"
}

start_server() {
  local ctx=$1
  docker rm -f luban647-llama >/dev/null 2>&1 || true
  docker run -d --name luban647-llama -p "127.0.0.1:${PORT}:8080" \
    -v "$WORK/models:/models:ro" "$IMAGE" \
    -m "/models/$MODEL" --host 0.0.0.0 --port 8080 \
    -c "$ctx" -t 1 -np 1 --metrics >/dev/null
  for i in $(seq 1 100); do
    code=$(curl -s -o "$WORK/health.json" -w '%{http_code}' --max-time 2 "http://127.0.0.1:${PORT}/health" || true)
    if [ "$code" = "200" ]; then
      echo "health=200 after ${i} tries ($(cat "$WORK/health.json"))"
      return 0
    fi
    sleep 3
  done
  echo "health check failed"
  docker logs luban647-llama 2>&1 | tail -20
  return 1
}

# ---------- 生产版 ----------
{
  echo "== 环境 =="
  echo "镜像: $IMAGE"
  docker image inspect "$IMAGE" --format 'image_id={{.Id}} size={{.Size}}'
  docker run --rm "$IMAGE" --version
  echo "模型: $MODEL ($(du -h "$WORK/models/$MODEL" | cut -f1), sha256=$(sha256sum "$WORK/models/$MODEL" | cut -c1-16)...)"
  echo "主机: $(uname -srm), $(nproc) vCPU, $(free -m | awk '/^Mem:/{print $2}') MiB RAM, 无 GPU"
  echo
  echo "== 启动命令（ctx=1024）：llama-server CPU 单线程 =="
  echo "docker run -d --name luban647-llama -p 127.0.0.1:${PORT}:8080 -v $WORK/models:/models:ro $IMAGE -m /models/$MODEL --host 0.0.0.0 --port 8080 -c 1024 -t 1 -np 1 --metrics"
  start_server 1024
  docker logs luban647-llama 2>&1 | grep -E "load_model|n_ctx_slot|listening" | head -6
  echo
  echo "== 1. 短请求，第一次（冷，无前缀缓存） =="
  client -mode short -max-tokens 8
  echo
  echo "== 2. 同一 prompt 第二次（命中 KV/前缀缓存） =="
  client -mode short -max-tokens 8
  echo
  echo "== 3. 失败路径一：prompt 超过上下文（2429 tokens > 1024） =="
  client -mode long -max-tokens 4
  echo
  echo "== 4. 错误配置 ctx=128：同一中等长度请求失败 =="
  start_server 128
  client -mode medium -max-tokens 4
  echo
  echo "== 5. 回滚到 ctx=1024：同一请求恢复成功 =="
  start_server 1024
  client -mode medium -max-tokens 4
  echo
  echo "== 6. 失败路径二：模型文件不存在 =="
  set +e
  docker run --rm --name luban647-missing -v "$WORK/models:/models:ro" "$IMAGE" \
    -m /models/missing.gguf --port 8080 2>&1 | tail -8
  echo "EXIT=${PIPESTATUS[0]}"
  set -e
  echo
  echo "== 7. 收掉本次容器 =="
  docker rm -f luban647-llama >/dev/null && echo "removed luban647-llama"
} > "$ROOT/raw/prod-llama.txt" 2>&1
cat "$ROOT/raw/prod-llama.txt"
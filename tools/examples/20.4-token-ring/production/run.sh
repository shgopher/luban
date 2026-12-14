#!/bin/sh
# 前置：redis:7.4.1 容器已映射 REDIS_PORT（默认 16379）到本机 6379。
# 只写自有键 luban204:*，不删容器、不删镜像、不动其他数据。
set -u
PORT=${REDIS_PORT:-16379}
BIN=/tmp/luban204-prod
cd "$(dirname "$0")" || exit 1
go build -o "$BIN" . || exit 1

echo "== 生产版 · $(go version) · Redis 7.4.1 · 端口 $PORT =="
run() { "$BIN" -addr 127.0.0.1:$PORT "$@"; echo "rc=$?"; }

echo "-- 场景 1：正常轮转三次 --"
run -mode init
run -mode enter -id A -epoch 1 -note q1
run -mode enter -id A -epoch 1 -note q2
run -mode enter -id B -epoch 1 -note q2
run -mode enter -id C -epoch 1 -note q3

echo "-- 场景 2：令牌丢失 → 停摆 → 唯一重建 --"
run -mode loss
run -mode enter -id A -epoch 1 -note q4
run -mode recover
run -mode enter -id A -epoch 1 -note replay-old-token

echo "-- 场景 3：新纪元继续；降级与恢复 --"
run -mode enter -id A -epoch 2 -note q4
run -mode degrade
run -mode enter -id B -epoch 2 -note q5
run -mode restore
run -mode show

echo "-- 场景 4：可退与失败路径 --"
run -mode dry-run
"$BIN" -addr 127.0.0.1:1 -mode show; echo "rc=$?"

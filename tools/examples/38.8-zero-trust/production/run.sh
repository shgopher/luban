#!/bin/sh
# 38.8 生产版复现：OPA 1.4.2 当 PDP，Go 客户端当 PEP。
# 镜像站前缀只影响拉取，容器里是官方 openpolicyagent/opa 1.4.2。
set -e
IMAGE=docker.m.daocloud.io/openpolicyagent/opa:1.4.2
NAME=luban388-opa

echo '== 1. 启动 PDP =='
docker run --rm -d --name "$NAME" -p 18188:8181 \
  -v "$PWD/policy.rego:/policy.rego:ro" \
  "$IMAGE" run --server --addr 0.0.0.0:8181 /policy.rego

echo '== 2. PEP 发五次请求 =='
go run .

echo '== 3. 停掉 PDP，看降级开关 =='
docker stop "$NAME" >/dev/null
OPA_URL=http://127.0.0.1:18999 ZT_FAIL_MODE=closed go run .
OPA_URL=http://127.0.0.1:18999 ZT_FAIL_MODE=open go run .

echo '== 4. 版本 =='
docker run --rm "$IMAGE" version | head -3

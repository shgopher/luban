#!/bin/bash
# FaaS 视角：一次调用一个进程、无状态、超时强杀、闲置为 0、可退。
set -u
H=/root/luban51-verify-20261216
echo "=== FaaS VIEW $(date -u +%Y-%m-%dT%H:%M:%SZ) ==="
echo "\$ docker image inspect alpine:3.20 --format {{index .RepoDigests 0}}"; docker image inspect alpine:3.20 --format '{{index .RepoDigests 0}}'
echo "--- 冷调用一：新建实例 ---"
t0=$(date +%s%N); docker run --rm --entrypoint /app/fn -v "$H/production/fn:/app" -e EVENT=hello alpine:3.20; rc=$?; t1=$(date +%s%N); echo "rc=$rc cold_ms=$(( (t1-t0)/1000000 ))"
echo "--- 冷调用二：上一次写的文件不在了 ---"
t0=$(date +%s%N); docker run --rm --entrypoint /app/fn -v "$H/production/fn:/app" -e EVENT=hello alpine:3.20; rc=$?; t1=$(date +%s%N); echo "rc=$rc cold_ms=$(( (t1-t0)/1000000 ))"
echo "--- 热进程：复用同一实例，第二次看见上次写的文件 ---"
docker rm -f luban51-fnwarm >/dev/null 2>&1
docker run -d --name luban51-fnwarm -v "$H/production/fn:/app" --entrypoint /bin/sleep alpine:3.20 3000 >/dev/null
t0=$(date +%s%N); docker exec -e EVENT=warm luban51-fnwarm /app/fn; rc=$?; t1=$(date +%s%N); echo "rc=$rc warm_ms=$(( (t1-t0)/1000000 ))"
t0=$(date +%s%N); docker exec -e EVENT=warm luban51-fnwarm /app/fn; rc=$?; t1=$(date +%s%N); echo "rc=$rc warm_ms=$(( (t1-t0)/1000000 ))"
echo "--- 失败路径：超过 2 秒被强杀 ---"
t0=$(date +%s%N); timeout 2 docker run --rm --entrypoint /app/fn -v "$H/production/fn:/app" -e EVENT=slow alpine:3.20; rc=$?; t1=$(date +%s%N); echo "rc=$rc elapsed_ms=$(( (t1-t0)/1000000 ))"
echo "--- 闲置与可退 ---"
docker rm -f luban51-fnwarm >/dev/null
echo "\$ docker ps -a --filter name=luban51-fn | wc -l"; docker ps -a --filter name=luban51-fn --format '{{.Names}}' | wc -l
echo "FAAS_DONE"

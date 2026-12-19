#!/bin/sh
# 74.5 生产版复现脚本：
#   - 起一个 Redis 8.10.2 容器（关持久化，只做实验）
#   - 在 golang:1.27.1-bookworm 容器里依次跑 8 个子命令
# 用法：在 production/ 目录下执行 sh verify.sh
set -eu

NET=luban745-net
NAME=luban745-redis

docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" --network "$NET" redis:8.10.2 \
  redis-server --save '' --appendonly no >/dev/null
sleep 1
docker exec "$NAME" redis-cli INFO server | grep -E 'redis_version|os:'

run() {
  docker run --rm --network "$NET" -v "$PWD":/src -w /src \
    -v luban745-gomod:/go -v luban745-gobuild:/root/.cache/go-build \
    -e GOPROXY=https://goproxy.cn,direct \
    golang:1.27.1-bookworm go run . "$@"
}

echo; echo "### 可验：Lua 原子脚本（8 批 × 25 并发，上限 3 次）"
run atomic
echo; echo "### 失败路径一：非原子 GET →（2ms 业务）→ INCR"
run race
echo; echo "### 可验 + 失败路径二：100 元预算 × 15000 次并发请求"
run budget
echo; echo "### 失败路径三：TTL 的三种写法"
run ttl
echo; echo "### 失败路径四：SCRIPT FLUSH 后 EVALSHA 报 NOSCRIPT"
run noscript
echo; echo "### 可退：降级开关 fc:degrade"
run degrade
echo; echo "### 失败路径五：Redis 被 docker pause，客户端 200ms 超时"
docker pause "$NAME" >/dev/null
run timeout
docker unpause "$NAME" >/dev/null
echo; echo "### 效果衡量：FNV-1a 哈希做 holdout 分流"
run holdout

echo; echo "### 清理"
docker rm -f "$NAME" >/dev/null
docker network rm "$NET" >/dev/null
echo "done"
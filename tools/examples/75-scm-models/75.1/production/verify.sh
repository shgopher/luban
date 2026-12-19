#!/bin/sh
# 75.1 生产版复现脚本：
#   - 起一个 PostgreSQL 16 容器（postgres:16-alpine，只做实验，不挂数据卷）
#   - 在 golang:1.27.1-bookworm 容器里依次跑子命令
# 用法：在 production/ 目录下执行 sh verify.sh
set -eu

NET=luban751-net
NAME=luban751-pg
GOMOD=luban751-gomod
GOBUILD=luban751-gobuild

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  docker volume rm "$GOMOD" "$GOBUILD" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" --network "$NET" \
  -e POSTGRES_PASSWORD=luban751 -e POSTGRES_DB=supply postgres:16-alpine >/dev/null

i=0
until docker exec "$NAME" pg_isready -U postgres -d supply >/dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -lt 30 ] || { echo "PostgreSQL 30 秒内没就绪"; exit 1; }
  sleep 1
done
docker exec "$NAME" psql -U postgres -d supply -tAc "SELECT version();"

run() {
  docker run --rm --network "$NET" -v "$PWD":/src -w /src \
    -v "$GOMOD":/go -v "$GOBUILD":/root/.cache/go-build \
    -e GOPROXY=https://goproxy.cn,direct \
    -e DATABASE_URL="postgres://postgres:luban751@$NAME:5432/supply?sslmode=disable" \
    golang:1.27.1-bookworm go run . "$@"
}

echo; echo "### 建表与灌数据"
run setup

echo; echo "### 对拍：SQL 算均值 / 标准差 / 安全库存 / 再订货点（与原理版同一组需求）"
run points

echo; echo "### 正常补货：第 1 天（库存位置 = 在手 + 在途 − 已分配）"
run reset
run plan 1
echo; echo "### 正常补货：第 2 天（在途 700 已算进库存位置）"
run plan 2
run summary

echo; echo "### 失败路径一：只看现存量（忽略在途与已分配），连跑 2 天"
run reset
run naive 1
run naive 2
run summary

echo; echo "### 失败路径二：两个补货 worker 并发（先查后写、无锁）"
run reset
run race naive
run summary

echo; echo "### 修复：同一段逻辑加行锁 SELECT ... FOR UPDATE"
run reset
run race lock
run summary

echo; echo "### 可退一：dry-run 只写建议，不落采购单"
run reset
run plan 1 --dry-run
run summary

echo; echo "### 可退二：补货总开关关闭 → 只写建议；打开后恢复下单"
run reset
run switch off
run plan 1
run summary
run switch on
run plan 1
run summary

echo; echo "### 清理"
cleanup
trap - EXIT
echo "done"
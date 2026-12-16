#!/bin/bash
# 远程 Ubuntu + Docker 真跑 34.5 生产级冒烟门禁；只建 luban345-* 资源，不删任何既有内容。
D=/root/luban345-20261216
echo "=== ENV ==="
date -u '+%Y-%m-%dT%H:%M:%SZ'
uname -sr
go version
docker --version
docker info --format 'driver={{.Driver}}'

echo "=== BUILD STATIC BINARIES ==="
cd "$D"
CGO_ENABLED=0 go build -o smoke-server server/main.go
CGO_ENABLED=0 go build -o smoke-runner runner/main.go
ls -l smoke-server smoke-runner

echo "=== NETWORK ==="
docker network create --driver bridge --subnet 172.31.55.0/24 luban345-net
docker network inspect luban345-net --format '{{.Name}} {{range .IPAM.Config}}{{.Subnet}}{{end}}'

echo "=== NORMAL SERVER (stock=10) ==="
docker run -d --name luban345-svc --network luban345-net -v "$D/smoke-server:/smoke-server:ro" alpine:3.20 /smoke-server -port 8080 -stock 10
echo "=== EMPTY SERVER (stock=0) ==="
docker run -d --name luban345-empty --network luban345-net -v "$D/smoke-server:/smoke-server:ro" alpine:3.20 /smoke-server -port 8080 -stock 0
sleep 2

echo "=== CASE 1: NORMAL 5 USERS ==="
docker run --rm --network luban345-net -v "$D/smoke-runner:/smoke-runner:ro" alpine:3.20 /smoke-runner -target http://luban345-svc:8080 -users 5 -qty 1
echo "CASE1_EXIT=$?"

echo "=== CASE 2: WRONG TARGET ==="
docker run --rm --network luban345-net -v "$D/smoke-runner:/smoke-runner:ro" alpine:3.20 /smoke-runner -target http://127.0.0.1:9 -users 1 -qty 1
echo "CASE2_EXIT=$?"

echo "=== CASE 3: EMPTY STOCK ==="
docker run --rm --network luban345-net -v "$D/smoke-runner:/smoke-runner:ro" alpine:3.20 /smoke-runner -target http://luban345-empty:8080 -users 1 -qty 1
echo "CASE3_EXIT=$?"

echo "=== SELF CREATED ==="
docker ps --filter 'name=luban345' --format '{{.Names}} {{.Status}} {{.Networks}}'
docker network ls --filter 'name=luban345' --format '{{.Name}} {{.Driver}}'
echo "=== END ==="

#!/bin/bash
set -u
echo "===== ENV ====="
uname -a | head -1
docker --version
go version
echo
echo "===== 1. 原理版：mock 通过、真实 HTTP 契约失败 ====="
cd /root/luban533-integration-20261216/principle
GOTOOLCHAIN=local go run . 2>&1
echo "PRINCIPLE_EXIT=$?"
echo
echo "===== 2. 生产版：真实 Postgres 容器（本次新建 luban533-pg-verify） ====="
docker rm -f luban533-pg-verify >/dev/null 2>&1 || true
docker run -d --name luban533-pg-verify -e POSTGRES_PASSWORD=test -e POSTGRES_DB=app -p 15433:5432 postgres:16-alpine >/dev/null
for i in $(seq 1 30); do
  docker exec luban533-pg-verify pg_isready -U postgres -d app >/dev/null 2>&1 && { echo "PG_READY after ${i}s"; break; }
  sleep 1
done
cd /root/luban533-pg-20261216
GOTOOLCHAIN=local DSN='postgres://postgres:test@127.0.0.1:15433/app?sslmode=disable' go run main.go 2>&1
echo "PROD_EXIT=$?"
echo
echo "===== 3. 失败路径：DB 未启动（错误端口） ====="
GOTOOLCHAIN=local DSN='postgres://postgres:test@127.0.0.1:15434/app?sslmode=disable&connect_timeout=3' go run main.go 2>&1 || echo "FAILPATH_EXIT=$?"
echo
echo "===== 4. 可退：删除本次容器 ====="
docker rm -f luban533-pg-verify
echo "REMOVED"

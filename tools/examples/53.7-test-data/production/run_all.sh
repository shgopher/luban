#!/usr/bin/env bash
# 53.7 生产版一键脚本（远程 Ubuntu 24.04 / Docker 29.10.2 实测）。
# 只创建本脚本内的 td537-pg 容器与 /root/luban537-... 目录；结束清理自己建的东西。
set -u
DSN='postgres://postgres:test@127.0.0.1:15437/app?sslmode=disable'
export DSN
BIN=./td537
C=td537-pg

echo "### 环境 ###"
go version
docker --version

echo "### 起库（--rm，结束自动删）###"
docker rm -f "$C" >/dev/null 2>&1 || true
docker run -d --rm --name "$C" \
  -e POSTGRES_PASSWORD=test -e POSTGRES_DB=app -p 15437:5432 \
  postgres:16-alpine >/dev/null
# 注意：必须走 TCP（-h 127.0.0.1）。postgres 初始化时只开 unix socket 临时服务，
# 默认 pg_isready 会命中它提前返回 ready，此时宿主端口还没起来，连接被 reset。
until docker exec "$C" pg_isready -U postgres -d app -h 127.0.0.1 >/dev/null 2>&1; do sleep 1; done
echo "pg_isready: $(docker exec "$C" pg_isready -U postgres -d app -h 127.0.0.1)"

echo "### 路径1 run-id：唯一前缀 + 清理，连跑两轮 ###"
"$BIN" run-id
echo "rc=$?"

echo "### 路径2 collide：硬编码 id=1 撞主键 ###"
"$BIN" collide
echo "rc=$?"

echo "### 路径3 leftover：不清理被父测试抓到 ###"
"$BIN" leftover
echo "rc=$?"

echo "### 路径4 dropall：按前缀批量删除（可退，只删自己前缀）###"
"$BIN" dropall
echo "rc=$?"

echo "### 收尾：只停本次容器（--rm 自动删除）###"
docker stop "$C" >/dev/null 2>&1 || true
# 等 --rm 把容器清掉，再核实；全程只碰本次建的 td537-pg。
for i in 1 2 3 4 5; do
  docker ps -a --filter name="$C" --format '{{.Names}}' | grep -q "$C" || break
  sleep 1
done
docker ps -a --filter name="$C" --format '{{.Names}}' | grep -q "$C" && echo "容器仍在" || echo "容器已删除（未触碰任何既有容器）"

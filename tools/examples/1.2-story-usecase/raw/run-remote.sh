#!/bin/bash
# 在远程 Ubuntu 上重跑 1.2 的全部证据：原生 Go + 远程 Docker 容器。
# 用法：ssh root@<host> 'bash -s' < raw/run-remote.sh
set -u
cd /root/luban12-20261216 || exit 1
export GO111MODULE=off
echo "ENV $(uname -sr) | $(go version) | docker=$(docker version --format '{{.Server.Version}}' 2>/dev/null)"

echo "=== PRINCIPLE NATIVE ==="
go run principle-main.go
echo "PRINCIPLE_EXIT=$?"

echo "=== BUILD STATIC ==="
CGO_ENABLED=0 go build -o /root/luban12-20261216/luban12-gate main.go && echo BUILD_GATE_OK
CGO_ENABLED=0 go build -o /root/luban12-20261216/luban12-principle principle-main.go && echo BUILD_PRINCIPLE_OK

echo "=== GATE NATIVE: PASS ==="
/root/luban12-20261216/luban12-gate
echo "GATE_EXIT=$?"
echo "=== GATE NATIVE: WEAK_ROLE ==="
/root/luban12-20261216/luban12-gate -stories bad-role.tsv
echo "GATE_EXIT=$?"
echo "=== GATE NATIVE: WEAK_VALUE ==="
/root/luban12-20261216/luban12-gate -stories bad-value.tsv
echo "GATE_EXIT=$?"
echo "=== GATE NATIVE: NO_BRANCH_OWNER ==="
/root/luban12-20261216/luban12-gate -cases bad-cases.tsv
echo "GATE_EXIT=$?"
echo "=== GATE NATIVE: AC_NO_NEGATIVE ==="
/root/luban12-20261216/luban12-gate -stories bad-negative.tsv
echo "GATE_EXIT=$?"
echo "=== GATE NATIVE: DRY_RUN ==="
/root/luban12-20261216/luban12-gate -stories bad-value.tsv -dry-run
echo "GATE_EXIT=$?"
echo "=== GATE NATIVE: READ_ERROR ==="
/root/luban12-20261216/luban12-gate -stories nope.tsv
echo "GATE_EXIT=$?"

echo "=== PRINCIPLE DOCKER alpine:3.20 ==="
docker run --rm -v /root/luban12-20261216:/work -w /work alpine:3.20 /work/luban12-principle
echo "DOCKER_PRINCIPLE_EXIT=$?"
echo "=== GATE DOCKER alpine:3.20 PASS ==="
docker run --rm -v /root/luban12-20261216:/work -w /work alpine:3.20 /work/luban12-gate
echo "DOCKER_GATE_EXIT=$?"
echo "=== GATE DOCKER alpine:3.20 WEAK_VALUE ==="
docker run --rm -v /root/luban12-20261216:/work -w /work alpine:3.20 /work/luban12-gate -stories bad-value.tsv
echo "DOCKER_GATE_EXIT=$?"
echo "=== GATE DOCKER alpine:3.20 DRY_RUN ==="
docker run --rm -v /root/luban12-20261216:/work -w /work alpine:3.20 /work/luban12-gate -stories bad-value.tsv -dry-run
echo "DOCKER_GATE_EXIT=$?"
echo "=== RUNNING CONTAINERS AFTER --rm ==="
docker ps --format '{{.Names}}' | wc -l

#!/bin/bash
# 远程复跑脚本（在远程服务器执行，工作目录 /root/luban46-20261216）
cd /root/luban46-20261216 || exit 1
CGO_ENABLED=0 GO111MODULE=off go build -o principle-bin ./principle || exit 1
CGO_ENABLED=0 GO111MODULE=off go build -o gate-bin ./production || exit 1

echo "=== ENV ==="
. /etc/os-release && echo "$PRETTY_NAME"
go version
docker version --format 'docker-server={{.Server.Version}}'

echo "=== PRINCIPLE native ==="
./principle-bin

echo "=== GATE bad native ==="
./gate-bin production/ledger/bad; echo "bad exit=$?"
echo "=== GATE good native ==="
./gate-bin production/ledger/good; echo "good exit=$?"

echo "=== DOCKER alpine:3.20 principle ==="
docker run --rm -v /root/luban46-20261216:/w -w /w alpine:3.20 ./principle-bin
echo "=== DOCKER alpine:3.20 gate good ==="
docker run --rm -v /root/luban46-20261216:/w -w /w alpine:3.20 ./gate-bin production/ledger/good; echo "docker-good exit=$?"
echo "=== DOCKER alpine:3.20 gate bad ==="
docker run --rm -v /root/luban46-20261216:/w -w /w alpine:3.20 ./gate-bin production/ledger/bad; echo "docker-bad exit=$?"

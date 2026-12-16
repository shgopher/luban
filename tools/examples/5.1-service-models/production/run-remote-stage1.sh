#!/bin/bash
# 在远程 Ubuntu 上跑：原理版（原生 + Docker）+ 生产版 IaaS/PaaS 视角证据。
# 只创建 /root/luban51-verify-20261216 与 luban51/*:20261216 镜像、luban51-* 容器。
set -u
H=/root/luban51-verify-20261216
cd "$H" || exit 1
echo "=== ENV $(date -u +%Y-%m-%dT%H:%M:%SZ) ==="
echo "\$ hostname && uname -r"; hostname; uname -r
echo "\$ . /etc/os-release && echo \$PRETTY_NAME"; . /etc/os-release; echo "$PRETTY_NAME"
echo "\$ /usr/local/go/bin/go version"; /usr/local/go/bin/go version
echo "\$ docker version --format {{.Server.Version}}"; docker version --format '{{.Server.Version}}'
echo "\$ docker image inspect alpine:3.20 --format {{index .RepoDigests 0}}"; docker image inspect alpine:3.20 --format '{{index .RepoDigests 0}}'

echo "=== PRINCIPLE NATIVE (go1.24.5/linux) ==="
(cd "$H/principle" && /usr/local/go/bin/go run main.go)

echo "=== PRINCIPLE REMOTE DOCKER (golang:1.24-alpine) ==="
docker run --rm -v "$H/principle:/src" -w /src golang:1.24-alpine /usr/local/go/bin/go run main.go

echo "=== BUILD BINARIES (CGO_ENABLED=0) ==="
(cd "$H" && CGO_ENABLED=0 /usr/local/go/bin/go build -o production/app/app ./production/app/main.go \
  && CGO_ENABLED=0 /usr/local/go/bin/go build -o production/fn/fn ./production/fn/main.go \
  && echo BUILD_OK)
echo "\$ sha256sum app fn"; sha256sum "$H/production/app/app" "$H/production/fn/fn"

echo "=== BUILD IMAGES ==="
docker build -q -t luban51/app:20261216 "$H/production/app"
docker build -q -t luban51/fn:20261216 "$H/production/fn"
echo "\$ docker images --digests luban51"; docker images --digests luban51

echo "=== IaaS VIEW: a machine you own the kernel of ==="
echo "\$ nproc"; nproc
echo "\$ free -m | head -2"; free -m | head -2
echo "\$ systemctl is-active ssh"; systemctl is-active ssh
echo "\$ sysctl kernel.hostname vm.swappiness"; sysctl kernel.hostname vm.swappiness
echo "\$ curl -s --noproxy '*' -o /dev/null -w '%{http_code}' http://127.0.0.1:1/ || echo CONNECTION_REFUSED"; curl -s --noproxy '*' -o /dev/null -w '%{http_code}' http://127.0.0.1:1/ 2>/dev/null || echo CONNECTION_REFUSED

echo "=== PaaS VIEW: platform keeps process up ==="
docker rm -f luban51-paas luban51-paas2 >/dev/null 2>&1
docker run -d --name luban51-paas --restart=unless-stopped -p 127.0.0.1:18081:8080 \
  --health-cmd 'wget -q -O- http://127.0.0.1:8080/healthz || exit 1' \
  --health-interval=2s --health-timeout=1s --health-retries=2 luban51/app:20261216
sleep 4
echo "\$ docker ps --filter name=luban51-paas"; docker ps --filter name=luban51-paas --format '{{.Names}} {{.Status}} {{.Ports}}'
echo "\$ docker inspect health/restart"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}}'
echo "\$ curl --noproxy '*' http://127.0.0.1:18081/"; curl -s --noproxy '*' http://127.0.0.1:18081/
echo "\$ docker logs luban51-paas"; docker logs luban51-paas 2>&1 | head -5

echo "--- kill -9, platform pulls it back ---"
docker kill -s KILL luban51-paas >/dev/null
sleep 4
echo "\$ docker inspect health/restart"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}} running={{.State.Running}}'
echo "\$ curl --noproxy '*' http://127.0.0.1:18081/"; curl -s --noproxy '*' http://127.0.0.1:18081/

echo "--- scaling decision is still yours ---"
docker run -d --name luban51-paas2 --restart=unless-stopped -p 127.0.0.1:18082:8080 luban51/app:20261216 >/dev/null
echo "\$ docker ps count"; docker ps --filter name=luban51-paas --format '{{.Names}}' | wc -l

echo "--- FAIL PATH 1: port already allocated ---"
echo "\$ docker run --rm -p 127.0.0.1:18081:8080 luban51/app:20261216"; docker run --rm -p 127.0.0.1:18081:8080 luban51/app:20261216 2>&1 | head -3; echo "rc=${PIPESTATUS[0]}"

echo "--- ROLLBACK ---"
docker rm -f luban51-paas luban51-paas2 >/dev/null
echo "\$ docker ps -a --filter name=luban51-paas"; docker ps -a --filter name=luban51-paas --format '{{.Names}}' | wc -l
echo "STAGE1_DONE"

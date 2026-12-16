#!/bin/bash
# 远程 Ubuntu 生产版证据：用 Docker Engine 29.10.2 + alpine:3.20 作「平台」，
# 分别演示 IaaS（你管内核）/PaaS（平台拉起进程）/FaaS（一次调用一个进程）。
# 只创建 luban51-* 容器，全部 --rm 或结束时 rm -f；不碰任何既有对象。
set -u
H=/root/luban51-verify-20261216
echo "=== ENV $(date -u +%Y-%m-%dT%H:%M:%SZ) ==="
echo "\$ hostname; uname -r; docker version --format {{.Server.Version}}"; hostname; uname -r; docker version --format '{{.Server.Version}}'
echo "\$ docker image inspect alpine:3.20 --format {{index .RepoDigests 0}}"; docker image inspect alpine:3.20 --format '{{index .RepoDigests 0}}'

echo "=== IaaS VIEW: 一台你负责内核与补丁的机器 ==="
echo "\$ nproc"; nproc
echo "\$ free -m | head -2"; free -m | head -2
echo "\$ systemctl is-active ssh"; systemctl is-active ssh
echo "\$ sysctl kernel.hostname vm.swappiness"; sysctl kernel.hostname vm.swappiness

echo "=== PaaS VIEW: 平台拉起进程，扩几个由你决定 ==="
docker rm -f luban51-paas luban51-paas2 >/dev/null 2>&1
docker run -d --name luban51-paas --restart=unless-stopped -p 127.0.0.1:18081:8080 \
  -v "$H/production/app:/app" --entrypoint /app/app \
  --health-cmd 'wget -q -O- http://127.0.0.1:8080/healthz || exit 1' \
  --health-interval=2s --health-timeout=1s --health-retries=2 alpine:3.20
sleep 5
echo "\$ docker ps --filter name=luban51-paas"; docker ps --filter name=luban51-paas --format '{{.Names}} {{.Status}} {{.Ports}}'
echo "\$ docker inspect"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}}'
echo "\$ curl --noproxy '*' http://127.0.0.1:18081/"; curl -s --noproxy '*' http://127.0.0.1:18081/
echo "\$ curl --noproxy '*' http://127.0.0.1:18081/healthz"; curl -s --noproxy '*' http://127.0.0.1:18081/healthz; echo

echo "--- 进程自己崩（curl /crash），平台按 restart 策略拉起 ---"
echo "\$ curl --noproxy '*' http://127.0.0.1:18081/crash"; curl -s --noproxy '*' http://127.0.0.1:18081/crash; echo
sleep 6
echo "\$ docker inspect"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}} running={{.State.Running}}'
echo "\$ curl --noproxy '*' http://127.0.0.1:18081/"; curl -s --noproxy '*' http://127.0.0.1:18081/

echo "--- 扩容：实例数仍是你说了算 ---"
docker run -d --name luban51-paas2 --restart=unless-stopped -p 127.0.0.1:18082:8080 \
  -v "$H/production/app:/app" --entrypoint /app/app alpine:3.20 >/dev/null
echo "\$ docker ps --filter name=luban51-paas --format {{.Names}} | wc -l"; docker ps --filter name=luban51-paas --format '{{.Names}}' | wc -l

echo "--- 失败路径 1：端口被占，平台拒绝起实例 ---"
echo "\$ timeout 8 docker run --rm -p 127.0.0.1:18081:8080 ... alpine:3.20"; out=$(timeout 8 docker run --rm -p 127.0.0.1:18081:8080 -v "$H/production/app:/app" --entrypoint /app/app alpine:3.20 2>&1); rc=$?; echo "$out" | head -3; echo "rc=$rc"

echo "--- 可退：删掉自建实例 ---"
docker rm -f luban51-paas luban51-paas2 >/dev/null
echo "\$ docker ps -a --filter name=luban51-paas | wc -l"; docker ps -a --filter name=luban51-paas --format '{{.Names}}' | wc -l

echo "=== FaaS VIEW: 一次调用一个进程，闲置不占实例 ==="
echo "--- 冷调用一 ---"
t0=$(date +%s%N); docker run --rm --entrypoint /app/fn -v "$H/production/fn:/app" -e EVENT=hello alpine:3.20; rc=$?; t1=$(date +%s%N); echo "rc=$rc cold_ms=$(( (t1-t0)/1000000 ))"
echo "--- 冷调用二（上一次写的文件不在了）---"
t0=$(date +%s%N); docker run --rm --entrypoint /app/fn -v "$H/production/fn:/app" -e EVENT=hello alpine:3.20; rc=$?; t1=$(date +%s%N); echo "rc=$rc cold_ms=$(( (t1-t0)/1000000 ))"
echo "--- 热进程：复用同一实例，第二次看见上次写的文件 ---"
docker run -d --name luban51-fnwarm -v "$H/production/fn:/app" --entrypoint /bin/sleep alpine:3.20 3000 >/dev/null
t0=$(date +%s%N); docker exec -e EVENT=warm luban51-fnwarm /app/fn; rc=$?; t1=$(date +%s%N); echo "rc=$rc warm_ms=$(( (t1-t0)/1000000 ))"
t0=$(date +%s%N); docker exec -e EVENT=warm luban51-fnwarm /app/fn; rc=$?; t1=$(date +%s%N); echo "rc=$rc warm_ms=$(( (t1-t0)/1000000 ))"
echo "--- 失败路径 2：超过 2 秒被强杀 ---"
t0=$(date +%s%N); timeout 2 docker run --rm --entrypoint /app/fn -v "$H/production/fn:/app" -e EVENT=slow alpine:3.20; rc=$?; t1=$(date +%s%N); echo "rc=$rc elapsed_ms=$(( (t1-t0)/1000000 ))"
echo "--- 闲置与可退 ---"
docker rm -f luban51-fnwarm >/dev/null
echo "\$ docker ps --filter name=luban51-fn | wc -l"; docker ps -a --filter name=luban51-fn --format '{{.Names}}' | wc -l
echo "STAGE2_DONE"

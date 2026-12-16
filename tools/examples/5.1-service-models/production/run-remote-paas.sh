#!/bin/bash
# PaaS 视角：平台拉起进程、健康检查、扩容由你决定、失败路径与可退。
set -u
H=/root/luban51-verify-20261216
echo "=== PaaS VIEW $(date -u +%Y-%m-%dT%H:%M:%SZ) ==="
docker rm -f luban51-paas luban51-paas2 >/dev/null 2>&1
docker run -d --name luban51-paas --restart=unless-stopped -p 127.0.0.1:19081:8080 \
  -v "$H/production/app:/app" --entrypoint /app/app \
  --health-cmd 'wget -q -O- http://127.0.0.1:8080/healthz || exit 1' \
  --health-interval=2s --health-timeout=1s --health-retries=2 alpine:3.20
sleep 4
echo "\$ docker ps --filter name=luban51-paas"; docker ps --filter name=luban51-paas --format '{{.Names}} {{.Status}} {{.Ports}}'
echo "\$ docker inspect"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}}'
echo "\$ curl --noproxy '*' http://127.0.0.1:19081/"; curl -s --noproxy '*' http://127.0.0.1:19081/
echo "\$ curl --noproxy '*' http://127.0.0.1:19081/healthz"; curl -s --noproxy '*' http://127.0.0.1:19081/healthz; echo

echo "--- 进程自己崩（curl /crash），平台按 restart 策略拉起 ---"
echo "\$ curl --noproxy '*' http://127.0.0.1:19081/crash"; curl -s --noproxy '*' http://127.0.0.1:19081/crash; echo
sleep 12
echo "\$ docker inspect"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}} running={{.State.Running}}'
echo "\$ curl --noproxy '*' http://127.0.0.1:19081/"; curl -s --noproxy '*' http://127.0.0.1:19081/
echo "\$ docker inspect (health AFTER recovery)"; docker inspect luban51-paas --format 'health={{.State.Health.Status}} restarts={{.RestartCount}}'

echo "--- 扩容：实例数仍是你说了算 ---"
docker run -d --name luban51-paas2 --restart=unless-stopped -p 127.0.0.1:19082:8080 \
  -v "$H/production/app:/app" --entrypoint /app/app alpine:3.20 >/dev/null
echo "\$ docker ps --filter name=luban51-paas | wc -l"; docker ps --filter name=luban51-paas --format '{{.Names}}' | wc -l

echo "--- 失败路径：端口被占，平台拒绝起新实例 ---"
echo "\$ timeout 25 docker run --rm -p 127.0.0.1:19081:8080 ... alpine:3.20"; out=$(timeout 25 docker run --rm -p 127.0.0.1:19081:8080 -v "$H/production/app:/app" --entrypoint /app/app alpine:3.20 2>&1); rc=$?; echo "$out"; echo "rc=$rc"

echo "--- 可退：删掉自建实例 ---"
docker rm -f luban51-paas luban51-paas2 >/dev/null
echo "\$ docker ps -a --filter name=luban51-paas | wc -l"; docker ps -a --filter name=luban51-paas --format '{{.Names}}' | wc -l
echo "PAAS_DONE"

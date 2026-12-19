#!/usr/bin/env bash
# 69.2 设备远程运维与诊断 示例一键复现：原理版（纯 Go）+ 生产版（Mosquitto 2.0.18 真设备代理/控制台）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

NET=luban692-net
MOSQ=luban692-mosq
GCACHE=/tmp/luban692-gocache
BIN=/tmp/luban692-bin
GO_IMG=golang:1.27.1-bookworm

cleanup() {
  for n in a1 a2 a3; do docker rm -f "luban692-$n" >/dev/null 2>&1 || true; done
  docker rm -f "$MOSQ" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  rm -rf "$GCACHE" "$BIN"
}
trap cleanup EXIT

echo "[1/3] 原理版：纯 Go 配置灰度、诊断分片、重启幂等"
{
  echo '$ go version && gofmt -l . && go vet ./... && go run ./principle'
  docker run --rm -v "$DIR:/src" -v "$GCACHE:/tmp/gocache" -w /src -e GOCACHE=/tmp/gocache "$GO_IMG" \
    sh -c 'go version; gofmt -l .; go vet ./... && go run ./principle' 2>&1
  echo "rc=$?"
} > raw/01-principle.txt 2>&1

{
  echo "== 环境 =="
  uname -srm
  docker version --format 'Docker {{.Server.Version}}'
  echo -n "Go: "; docker run --rm "$GO_IMG" go version
} > raw/00-env.txt 2>&1

echo "[2/3] 编译二进制并启动 Mosquitto 2.0.18 与 3 台设备代理"
docker network create "$NET" >/dev/null 2>&1 || true
docker rm -f "$MOSQ" >/dev/null 2>&1 || true
docker run -d --name "$MOSQ" --network "$NET" alpine:3.20 \
  sh -c 'apk add --no-cache mosquitto mosquitto-clients >/dev/null 2>&1 && printf "listener 1883\nallow_anonymous true\n" > /tmp/mosq.conf && exec mosquitto -c /tmp/mosq.conf' >/dev/null
mkdir -p "$BIN"
docker run --rm -v "$DIR:/src" -v "$GCACHE:/tmp/gocache" -v "$BIN:/out" -w /src -e GOCACHE=/tmp/gocache "$GO_IMG" \
  sh -c 'go build -o /out/ops ./ops'
for i in $(seq 1 40); do
  docker exec "$MOSQ" sh -c 'nc -z 127.0.0.1 1883' >/dev/null 2>&1 && break
  sleep 1
done

docker run -d --name luban692-a1 --network "$NET" -v "$BIN:/bin" "$GO_IMG" /bin/ops -role=agent -device=D-1001 -broker "$MOSQ:1883" >/dev/null
docker run -d --name luban692-a2 --network "$NET" -v "$BIN:/bin" "$GO_IMG" /bin/ops -role=agent -device=D-1002 -broker "$MOSQ:1883" -busy >/dev/null
docker run -d --name luban692-a3 --network "$NET" -v "$BIN:/bin" "$GO_IMG" /bin/ops -role=agent -device=D-1003 -broker "$MOSQ:1883" >/dev/null
sleep 2

echo "[3/3] 生产版：控制台跑完整场景（D-1004 离线）"
{
  echo "== broker 版本 =="
  docker exec "$MOSQ" sh -c 'mosquitto -h 2>&1 | head -1'
  echo
  echo "== 设备代理日志 =="
  echo '$ docker logs luban692-a1'
  docker logs luban692-a1 2>&1
  echo '$ docker logs luban692-a2'
  docker logs luban692-a2 2>&1
  echo
  echo "== 运维控制台 =="
  echo '$ /bin/ops -role=ops -broker luban692-mosq:1883'
  docker run --rm --network "$NET" -v "$BIN:/bin" "$GO_IMG" /bin/ops -role=ops -broker "$MOSQ:1883" 2>&1
  echo "rc=$?"
} > raw/02-prod.txt 2>&1

{
  echo "== 清理后残留 =="
  cleanup
  echo "luban692 containers: $(docker ps -a --format '{{.Names}}' | grep -c '^luban692' || true)"
  echo "luban692 networks: $(docker network ls --format '{{.Name}}' | grep -c '^luban692' || true)"
} > raw/03-cleanup.txt 2>&1

echo "完成：raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt、raw/03-cleanup.txt"

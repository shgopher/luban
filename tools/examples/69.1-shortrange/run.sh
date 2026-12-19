#!/usr/bin/env bash
# 69.1 短距与低功耗协议 示例一键复现：原理版（纯 Go 算账）+ 生产版协议网关（真实 Mosquitto 2.0.18）
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$DIR"
mkdir -p raw

NET=luban691s-net
MOSQ=luban691s-mosq
GCACHE=/tmp/luban691s-gocache
GO_IMG=golang:1.27.1-bookworm
GO=(docker run --rm --network "$NET" -v "$DIR:/src" -v "$GCACHE:/tmp/gocache" -w /src -e GOCACHE=/tmp/gocache "$GO_IMG")

cleanup() {
  docker rm -f "$MOSQ" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  rm -rf "$GCACHE"
}
trap cleanup EXIT

echo "[1/3] 原理版：LoRaWAN 空气时间与 BLE 连接间隔电量账"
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

echo "[2/3] 启动 Mosquitto 2.0.18 并跑协议网关（bridge）"
docker network create "$NET" >/dev/null 2>&1 || true
docker rm -f "$MOSQ" >/dev/null 2>&1 || true
docker run -d --name "$MOSQ" --network "$NET" alpine:3.20 \
  sh -c 'apk add --no-cache mosquitto mosquitto-clients >/dev/null 2>&1 && printf "listener 1883\nallow_anonymous true\n" > /tmp/mosq.conf && exec mosquitto -c /tmp/mosq.conf' >/dev/null
for i in $(seq 1 40); do
  docker exec "$MOSQ" sh -c 'nc -z 127.0.0.1 1883' >/dev/null 2>&1 && break
  sleep 4
done

{
  echo "== broker 版本 =="
  docker exec "$MOSQ" sh -c 'mosquitto -h 2>&1 | head -1'
  echo
  echo "== 订阅 iot/#，网关 bridge 模式发布 =="
  docker exec "$MOSQ" sh -c 'rm -f /tmp/sub.out'
  docker exec -d "$MOSQ" sh -c 'mosquitto_sub -h 127.0.0.1 -t "iot/#" -v -C 5 -W 15 > /tmp/sub.out 2>&1'
  sleep 4
  echo "$ go run ./gateway -mode=bridge -broker $MOSQ:1883"
  "${GO[@]}" sh -c "go vet ./... && go run ./gateway -mode=bridge -broker $MOSQ:1883" 2>&1
  echo "rc=$?"
  sleep 2
  echo
  echo "== 订阅端实际收到的 5 条桥接消息（mosquitto_sub -t iot/# -v）=="
  docker exec "$MOSQ" cat /tmp/sub.out
} > raw/02-bridge.txt 2>&1

echo "[3/3] 可退：shadow 模式只解析不发布"
{
  echo "== 重启前先备份网关开关：-mode=shadow（只解析不发布）=="
  docker exec "$MOSQ" sh -c 'rm -f /tmp/sub2.out'
  docker exec -d "$MOSQ" sh -c 'mosquitto_sub -h 127.0.0.1 -t "iot/#" -v -C 1 -W 4 > /tmp/sub2.out 2>&1'
  sleep 4
  echo "$ go run ./gateway -mode=shadow -broker $MOSQ:1883"
  "${GO[@]}" sh -c "go run ./gateway -mode=shadow -broker $MOSQ:1883" 2>&1
  echo "rc=$?"
  sleep 4
  echo
  echo "== 订阅端 4 秒内收到（空即未发布）=="
  docker exec "$MOSQ" cat /tmp/sub2.out
  echo "订阅进程 rc=(超时退出，属预期)"
} > raw/03-shadow.txt 2>&1

{
  echo "== 清理后残留 =="
  cleanup
  echo "luban691s containers: $(docker ps -a --format '{{.Names}}' | grep -c '^luban691s' || true)"
  echo "luban691s networks: $(docker network ls --format '{{.Name}}' | grep -c '^luban691s' || true)"
} > raw/04-cleanup.txt 2>&1

echo "完成：raw/00-env.txt、raw/01-principle.txt、raw/02-bridge.txt、raw/03-shadow.txt、raw/04-cleanup.txt"
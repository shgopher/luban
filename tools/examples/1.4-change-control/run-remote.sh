#!/bin/sh
# 在远程 Ubuntu 上运行：先原生 Go，再远程 Docker；只创建本目录与 raw 文件，不删除任何既有对象。
set -eu
BASE=/root/luban14-20261216
D=$BASE/tools/examples/1.4-change-control
RAW=$D/raw
mkdir -p "$RAW"

{
  printf 'HOST=%s\n' "$(hostname)"
  uname -sr
  /usr/local/go/bin/go version
  docker --version
  printf 'IMAGE=golang:1.24-alpine\n'
} > "$RAW/env.txt"

cd "$D/principle"
GO111MODULE=off /usr/local/go/bin/go run . > "$RAW/remote-native-principle.txt"

cd "$D/production"
GO111MODULE=off /usr/local/go/bin/go build -o gate-native .
set +e
./gate-native -cr cr-good.json > "$RAW/remote-native-good.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-native-good.txt"
./gate-native -cr cr-good.json -apply -ledger ledger-native.jsonl >> "$RAW/remote-native-good.txt"; printf 'apply_exit=%s\n' "$?" >> "$RAW/remote-native-good.txt"
./gate-native -cr cr-good.json -withdraw -ledger ledger-native.jsonl >> "$RAW/remote-native-good.txt"; printf 'withdraw_exit=%s\n' "$?" >> "$RAW/remote-native-good.txt"
cat ledger-native.jsonl >> "$RAW/remote-native-good.txt"
./gate-native -cr cr-missing.json > "$RAW/remote-native-missing.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-native-missing.txt"
./gate-native -cr cr-emergency.json > "$RAW/remote-native-emergency.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-native-emergency.txt"
./gate-native -cr cr-bad-swap.json > "$RAW/remote-native-bad-swap.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-native-bad-swap.txt"
set -e

docker run --rm -v "$BASE:$BASE" -w "$D/principle" -e GO111MODULE=off golang:1.24-alpine \
  go run . > "$RAW/remote-docker-principle.txt"

docker run --rm -v "$BASE:$BASE" -w "$D/production" -e GO111MODULE=off \
  golang:1.24-alpine sh -c 'CGO_ENABLED=0 go build -o gate-docker .'
set +e
docker run --rm -v "$BASE:$BASE" -w "$D/production" alpine:3.20 ./gate-docker -cr cr-good.json \
  > "$RAW/remote-docker-good.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-docker-good.txt"
docker run --rm -v "$BASE:$BASE" -w "$D/production" alpine:3.20 ./gate-docker -cr cr-good.json -apply -ledger ledger-docker.jsonl \
  >> "$RAW/remote-docker-good.txt"; printf 'apply_exit=%s\n' "$?" >> "$RAW/remote-docker-good.txt"
docker run --rm -v "$BASE:$BASE" -w "$D/production" alpine:3.20 ./gate-docker -cr cr-good.json -withdraw -ledger ledger-docker.jsonl \
  >> "$RAW/remote-docker-good.txt"; printf 'withdraw_exit=%s\n' "$?" >> "$RAW/remote-docker-good.txt"
cat ledger-docker.jsonl >> "$RAW/remote-docker-good.txt"
docker run --rm -v "$BASE:$BASE" -w "$D/production" alpine:3.20 ./gate-docker -cr cr-missing.json \
  > "$RAW/remote-docker-missing.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-docker-missing.txt"
docker run --rm -v "$BASE:$BASE" -w "$D/production" alpine:3.20 ./gate-docker -cr cr-emergency.json \
  > "$RAW/remote-docker-emergency.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-docker-emergency.txt"
docker run --rm -v "$BASE:$BASE" -w "$D/production" alpine:3.20 ./gate-docker -cr cr-bad-swap.json \
  > "$RAW/remote-docker-bad-swap.txt"; printf 'exit=%s\n' "$?" >> "$RAW/remote-docker-bad-swap.txt"
set -e

printf 'REMOTE VERIFY DONE\n'

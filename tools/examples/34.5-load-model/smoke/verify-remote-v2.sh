#!/bin/bash
# 远程 Ubuntu + Docker 六种压测实验；分阶段跑，只建 luban345-* 资源，不删任何既有内容。
D=/root/luban345-20261216
BIN=/bin/smoke-runner
SRV=/bin/smoke-server
STAGE=$1

case "$STAGE" in
setup)
  echo "=== ENV ==="
  date -u '+%Y-%m-%dT%H:%M:%SZ'
  uname -sr
  go version
  docker --version
  echo "=== BUILD ==="
  cd "$D/smoke"
  CGO_ENABLED=0 go build -o "$D/bin-smoke-server" server/main.go
  CGO_ENABLED=0 go build -o "$D/bin-smoke-runner" runner/main.go
  ls -l "$D/bin-smoke-server" "$D/bin-smoke-runner"
  echo "=== NETWORK (reuse) ==="
  docker network inspect luban345-net --format '{{.Name}} {{range .IPAM.Config}}{{.Subnet}}{{end}}'
  echo "=== SERVERS ==="
  docker run -d --name luban345-svc5 --network luban345-net -v "$D/bin-smoke-server:$SRV:ro" alpine:3.20 "$SRV" -port 8080 -workers 32 -latency 5 -stock 100000
  docker run -d --name luban345-empty5 --network luban345-net -v "$D/bin-smoke-server:$SRV:ro" alpine:3.20 "$SRV" -port 8080 -workers 32 -latency 5 -stock 0
  docker run -d --name luban345-svc5b --network luban345-net -v "$D/bin-smoke-server:$SRV:ro" alpine:3.20 "$SRV" -port 8080 -workers 32 -latency 5 -stock 100000
  sleep 2
  docker ps --filter 'name=luban345' --format '{{.Names}} {{.Status}} {{.Networks}}'
  ;;
smoke)
  echo "=== SMOKE NORMAL ==="
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode smoke -target http://luban345-svc5:8080 -users 5 -qty 1
  echo "SMOKE_NORMAL_EXIT=$?"
  echo "=== SMOKE WRONG TARGET ==="
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode smoke -target http://127.0.0.1:9 -users 1
  echo "SMOKE_WRONG_EXIT=$?"
  echo "=== SMOKE EMPTY STOCK ==="
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode smoke -target http://luban345-empty5:8080 -users 1
  echo "SMOKE_EMPTY_EXIT=$?"
  ;;
load)
  echo "=== LOAD PASS CASE 50 QPS ==="
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode load -target http://luban345-svc5:8080 -rate 20 -duration 20s
  echo "LOAD_PASS_EXIT=$?"
  echo "=== LOAD FAIL CASE 200 QPS (overload) ==="
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode load -target http://luban345-svc5:8080 -rate 200 -duration 20s
  echo "LOAD_FAIL_EXIT=$?"
  ;;
stress)
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode stress -target http://luban345-svc5:8080 -steps 1,2,4,8,16,32,64,128 -stage 3s
  echo "STRESS_EXIT=$?"
  ;;
spike)
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode spike -target http://luban345-svc5:8080 -rate 50 -duration 30s
  echo "SPIKE_EXIT=$?"
  ;;
soak)
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode soak -target http://luban345-svc5:8080 -rate 50 -duration 60s
  echo "SOAK_EXIT=$?"
  ;;
chaos)
  docker run --rm --network luban345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode chaos -targets http://luban345-svc5:8080,http://luban345-svc5b:8080 -rate 50 -duration 18s -windows 6 > "$D/chaos.log" 2>&1 &
  PID=$!
  sleep 6
  echo "=== STOP ONE TARGET AT 6s ==="
  docker stop -t 1 luban345-svc5
  sleep 6
  echo "=== START IT BACK AT 12s ==="
  docker start luban345-svc5
  wait "$PID"
  echo "CHAOS_EXIT=$?"
  cat "$D/chaos.log"
  ;;
*)
  echo "usage: $0 setup|smoke|load|stress|spike|soak|chaos"
  ;;
esac

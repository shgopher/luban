#!/bin/bash
# 本地 Docker 六种压测实验：远程负载过高（load average 50+）时退本地，稳定复现。
D=/Users/shgopher/Desktop/family/luban/tools/examples/34.5-load-model/smoke
OUT=$D/raw-local
BIN=/bin/smoke-runner
SRV=/bin/smoke-server
STAGE=$1
mkdir -p "$OUT"

case "$STAGE" in
setup)
  echo "=== ENV LOCAL ==="
  date -u '+%Y-%m-%dT%H:%M:%SZ'
  uname -sr
  go version
  docker --version
  echo "=== BUILD linux/amd64 STATIC ==="
  cd "$D"
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$D/bin-smoke-server" server/main.go
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$D/bin-smoke-runner" runner/main.go
  ls -l "$D/bin-smoke-server" "$D/bin-smoke-runner"
  echo "=== NETWORK ==="
  docker network create --driver bridge --subnet 172.31.56.0/24 l345-net 2>/dev/null || true
  docker network inspect l345-net --format '{{.Name}} {{range .IPAM.Config}}{{.Subnet}}{{end}}'
  echo "=== SERVERS ==="
  docker run -d --name l345-svc --network l345-net -v "$D/bin-smoke-server:$SRV:ro" alpine:3.20 "$SRV" -port 8080 -workers 32 -latency 5 -stock 100000
  docker run -d --name l345-empty --network l345-net -v "$D/bin-smoke-server:$SRV:ro" alpine:3.20 "$SRV" -port 8080 -workers 32 -latency 5 -stock 0
  docker run -d --name l345-svc2 --network l345-net -v "$D/bin-smoke-server:$SRV:ro" alpine:3.20 "$SRV" -port 8080 -workers 32 -latency 5 -stock 100000
  sleep 2
  docker ps --filter 'name=l345' --format '{{.Names}} {{.Status}} {{.Networks}}'
  ;;
smoke)
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode smoke -target http://l345-svc:8080 -users 5 -qty 1
  echo "SMOKE_NORMAL_EXIT=$?"
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode smoke -target http://127.0.0.1:9 -users 1
  echo "SMOKE_WRONG_EXIT=$?"
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode smoke -target http://l345-empty:8080 -users 1
  echo "SMOKE_EMPTY_EXIT=$?"
  ;;
load)
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode load -target http://l345-svc:8080 -rate 800 -duration 20s
  echo "LOAD_PASS_EXIT=$?"
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode load -target http://l345-svc:8080 -rate 8000 -duration 20s
  echo "LOAD_FAIL_EXIT=$?"
  ;;
stress)
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode stress -target http://l345-svc:8080 -steps 1,2,4,8,16,32,64,128 -stage 3s
  echo "STRESS_EXIT=$?"
  ;;
spike)
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode spike -target http://l345-svc:8080 -rate 3000 -duration 30s
  echo "SPIKE_EXIT=$?"
  ;;
soak)
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode soak -target http://l345-svc:8080 -rate 400 -duration 60s
  echo "SOAK_EXIT=$?"
  ;;
chaos)
  docker run --rm --network l345-net -v "$D/bin-smoke-runner:$BIN:ro" alpine:3.20 "$BIN" -mode chaos -targets http://l345-svc:8080,http://l345-svc2:8080 -rate 100 -duration 18s -windows 6 > "$OUT/chaos.log" 2>&1 &
  PID=$!
  sleep 6
  echo "=== STOP ONE TARGET AT 6s ==="
  docker stop -t 1 l345-svc
  sleep 6
  echo "=== START IT BACK AT 12s ==="
  docker start l345-svc
  wait "$PID"
  echo "CHAOS_EXIT=$?"
  cat "$OUT/chaos.log"
  ;;
*)
  echo "usage: $0 setup|smoke|load|stress|spike|soak|chaos"
  ;;
esac

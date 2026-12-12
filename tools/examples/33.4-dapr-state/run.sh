#!/bin/bash
# 33.4 Dapr 五步复跑；不执行 dapr uninstall --all（不动已有环境）。
set -uo pipefail
export PATH="$HOME/.workbuddy/bin:$HOME/.dapr/bin:$PATH"
export DOCKER_HOST=unix://$HOME/.docker/run/docker.sock
CURL="curl --noproxy * -sS"
DIR="$(cd "$(dirname "$0")" && pwd)"
LAB=/tmp/dapr-lab
mkdir -p "$LAB"
go build -o "$LAB/dapr-app" "$DIR/app.go"

cleanup() {
  for p in $(pgrep -f '^/Users/shgopher/.dapr/bin/daprd.*--app-id (order|inventory)' 2>/dev/null) $(pgrep -f '^/tmp/dapr-lab/dapr-app' 2>/dev/null); do
    kill "$p" 2>/dev/null
  done
}
trap cleanup EXIT

echo "===== 0. 版本 ====="
dapr --version

echo "===== 1. 装（若未初始化） ====="
if [ ! -d "$HOME/.dapr/components" ]; then
  dapr init --runtime-version 1.19.3
else
  echo "已有 ~/.dapr/components，跳过 init"
fi

echo "===== 2. 起 ====="
rm -f /tmp/dapr-events.txt
APP_ID=order APP_PORT=8080 dapr run --app-id order --app-port 8080 --dapr-http-port 3500 -- "$LAB/dapr-app" > "$LAB/order.log" 2>&1 &
for i in $(seq 1 80); do
  code=$($CURL -o /dev/null -w '%{http_code}' http://localhost:3500/v1.0/healthz 2>/dev/null)
  [ "$code" = "204" ] && break
  sleep 0.25
done
echo "order healthz=$code"
pgrep -fl '^/Users/shgopher/.dapr/bin/daprd' | head -1

echo "===== 3. 连：状态与服务调用 ====="
$CURL -o /dev/null -w 'POST state -> %{http_code}\n' -X POST http://localhost:3500/v1.0/state/statestore -H 'Content-Type: application/json' -d '[{"key":"foo","value":{"n":1,"s":"bar"}}]'
$CURL -w 'GET state -> %{http_code}\n' http://localhost:3500/v1.0/state/statestore/foo

APP_ID=inventory APP_PORT=8081 dapr run --app-id inventory --app-port 8081 --dapr-http-port 3501 -- "$LAB/dapr-app" > "$LAB/inventory.log" 2>&1 &
for i in $(seq 1 80); do
  code2=$($CURL -o /dev/null -w '%{http_code}' http://localhost:3501/v1.0/healthz 2>/dev/null)
  [ "$code2" = "204" ] && break
  sleep 0.25
done
$CURL -w '\ninvoke -> %{http_code}\n' http://localhost:3500/v1.0/invoke/inventory/method/reserve

echo "===== 4. 验：发布订阅 ====="
$CURL -o /dev/null -w 'publish -> %{http_code}\n' -X POST http://localhost:3500/v1.0/publish/pubsub/order.placed -H 'Content-Type: application/json' -d '{"orderId":"1001","qty":2}'
for i in $(seq 1 40); do [ -s /tmp/dapr-events.txt ] && break; sleep 0.25; done
cat /tmp/dapr-events.txt

echo "===== 5. 失败路径 ====="
$CURL -w '\nbad component -> %{http_code}\n' -X POST http://localhost:3500/v1.0/state/nope -H 'Content-Type: application/json' -d '[{"key":"x","value":1}]'
APP_ID=clash APP_PORT=8082 dapr run --app-id clash --app-port 8082 --dapr-http-port 3500 -- "$LAB/dapr-app" 2>&1 | grep -E 'invalid configuration|Port 3500' | head -2 || true

echo "===== 6. 退 ====="
OID=$(pgrep -f '^/Users/shgopher/.dapr/bin/daprd.*--app-id order' | head -1)
kill "$OID" 2>/dev/null
$CURL -m 2 http://localhost:3500/v1.0/healthz 2>&1 | head -1
$CURL -o /dev/null -w 'another sidecar -> %{http_code}\n' http://localhost:3501/v1.0/healthz

#!/bin/sh
# 用法：sh run.sh lock 18081      # 本机，跑完删容器
#      KEEP=1 sh run.sh nolock 18082  # 远程：保留自建容器，不删任何东西
set -eu
MODE=${1:-lock}
PORT=${2:-18081}
RUN_ID=${RUN_ID:-$(date +%H%M%S)}
ROOT=$(cd "$(dirname "$0")" && pwd)
NAME="luban92-${MODE}-${PORT}-${RUN_ID}"

case "$(uname -m)" in
  arm64|aarch64) ARCH=arm64 ;;
  x86_64)        ARCH=amd64 ;;
  *)             ARCH=$(go env GOARCH) ;;
esac
BIN="$ROOT/origin-$ARCH"
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -o "$BIN" "$ROOT/origin/main.go"
chmod +x "$BIN"

echo "== env =="
echo "go: $(go version)"
echo "nginx image: $(docker image inspect nginx:1.27.5-alpine --format '{{index .RepoDigests 0}}')"
echo "mode=$MODE port=$PORT container=$NAME binary=$BIN delay_ms=${DELAY_MS:-0}"

docker run -d --name "$NAME" -p "127.0.0.1:$PORT:8080" \
  -e "DELAY_MS=${DELAY_MS:-0}" \
  -v "$ROOT/$MODE.conf:/etc/nginx/nginx.conf:ro" \
  -v "$BIN:/origin:ro" \
  --entrypoint /bin/sh nginx:1.27.5-alpine \
  -c '/origin & exec nginx -g "daemon off;"' >/dev/null

i=0
until curl -fsS "http://127.0.0.1:$PORT/__count" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -gt 50 ]; then echo "容器没起来："; docker logs "$NAME"; exit 1; fi
  sleep 0.2
done

echo "== phase 1: 12 个并发请求 =="
seq 1 12 | xargs -P 12 -I{} curl -s -o /dev/null -w '%{http_code}\n' "http://127.0.0.1:$PORT/asset.js" | sort | uniq -c
FOLLOW=$(curl -sD - -o /dev/null "http://127.0.0.1:$PORT/asset.js" | grep -i '^x-cache-status:' | tr -d '\r' | cut -d' ' -f2)
O1=$(curl -s "http://127.0.0.1:$PORT/__count")
echo "follow-up cache=$FOLLOW origin_count=$O1 origin_rate=$(awk -v o="$O1" 'BEGIN{printf "%.1f%%", o/12*100}')"

echo "== phase 2: TTL 过期后源站返回 503，发 1 个请求 =="
sleep 3
curl -s "http://127.0.0.1:$PORT/__toggle?fail=1"
curl -sD - "http://127.0.0.1:$PORT/asset.js" | grep -iE '^(HTTP/|X-Cache-Status:)' | tr -d '\r'
O2=$(curl -s "http://127.0.0.1:$PORT/__count")
echo "origin_count_delta=$((O2 - O1))"

echo "== rollback: 源站恢复，再发 1 个请求 =="
curl -s "http://127.0.0.1:$PORT/__toggle?fail=0"
curl -sD - "http://127.0.0.1:$PORT/asset.js" | grep -iE '^(HTTP/|X-Cache-Status:)' | tr -d '\r'
echo "origin_count_final=$(curl -s "http://127.0.0.1:$PORT/__count")"

echo "== origin log (last 15) =="
docker logs "$NAME" 2>&1 | grep '^ORIGIN ' | tail -15

if [ "${KEEP:-0}" = "1" ]; then
  echo "KEEP=1: 自建容器 $NAME 保留；未删除远程任何内容"
else
  docker rm -f "$NAME" >/dev/null
  echo "cleanup: removed local container $NAME"
fi

#!/bin/sh
# 用法：sh run.sh reuse 18094       # 本机，跑完删自建容器
#      KEEP=1 sh run.sh reuse 18094  # 远程：保留自建容器，不删远程任何东西
set -eu
MODE=${1:-reuse}
PORT=${2:-18094}
RUN_ID=${RUN_ID:-$(date +%H%M%S)}
ROOT=$(cd "$(dirname "$0")" && pwd)
NAME="luban95-${MODE}-${PORT}-${RUN_ID}"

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
echo "mode=$MODE port=$PORT container=$NAME binary=$BIN"

docker run -d --name "$NAME" -p "127.0.0.1:$PORT:8080" \
  -v "$ROOT/$MODE.conf:/etc/nginx/nginx.conf:ro" \
  -v "$BIN:/origin:ro" \
  --entrypoint /bin/sh nginx:1.27.5-alpine \
  -c '/origin & exec nginx -g "daemon off;"' >/dev/null

i=0
until curl -fsS "http://127.0.0.1:$PORT/api" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -gt 50 ]; then echo "容器没起来："; docker logs "$NAME"; exit 1; fi
  sleep 0.2
done

echo "== phase 1: 12 次顺序请求 /api =="
seq 1 12 | xargs -I{} curl -s -o /dev/null -w '%{http_code}\n' "http://127.0.0.1:$PORT/api" | sort | uniq -c
STATS=$(docker exec "$NAME" cat /tmp/stats)
echo "origin stats (新建TCP连接数 请求数): $STATS"

echo "== nginx access log (ct= 到源站建连耗时, '-' 表示复用未新建) =="
docker logs "$NAME" 2>&1 | grep 'ct=' | tail -14

echo "== failure 1: 源站返回 503 =="
docker exec "$NAME" sh -c 'echo down > /tmp/mode'
curl -sD - -o /dev/null "http://127.0.0.1:$PORT/api" | grep -iE '^(HTTP/|X-Origin:)' | tr -d '\r'

echo "== failure 2: 源站处理超过 read_timeout 5s -> 504 =="
docker exec "$NAME" sh -c 'echo slow > /tmp/mode'
curl -s -o /dev/null -w 'http_code=%{http_code} total=%{time_total}s\n' --max-time 9 "http://127.0.0.1:$PORT/api"

echo "== rollback: 源站恢复，再发 1 个请求 =="
docker exec "$NAME" sh -c 'echo normal > /tmp/mode'
curl -s -o /dev/null -w 'http_code=%{http_code}\n' "http://127.0.0.1:$PORT/api"

if [ "${KEEP:-0}" = "1" ]; then
  echo "KEEP=1: 自建容器 $NAME 保留；未删除远程任何内容"
else
  docker rm -f "$NAME" >/dev/null
  echo "cleanup: removed local container $NAME"
fi

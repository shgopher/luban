#!/bin/sh
# 用法：sh run.sh 18090                     # 本机，跑完删自建容器
#      KEEP=1 sh run.sh 18091               # 远程：保留自建容器，不删任何东西
set -eu
PORT=${1:-18090}
RUN_ID=${RUN_ID:-$(date +%H%M%S)}
ROOT=$(cd "$(dirname "$0")" && pwd)
NAME="luban93-key-${PORT}-${RUN_ID}"
BASE="http://127.0.0.1:${PORT}"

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
echo "port=$PORT container=$NAME binary=$BIN"

docker run -d --name "$NAME" -p "127.0.0.1:${PORT}:8080" \
  -v "$ROOT/nginx.conf:/etc/nginx/nginx.conf:ro" \
  -v "$BIN:/origin:ro" \
  --entrypoint /bin/sh nginx:1.27.5-alpine \
  -c '/origin & exec nginx -g "daemon off;"' >/dev/null

i=0
until curl -fsS "$BASE/__ping" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -gt 50 ]; then echo "容器没起来："; docker logs "$NAME"; exit 1; fi
  sleep 0.2
done

URLS="/static/app.js /static/app.js?utm_source=wechat /static/app.js?utm_source=xhs&utm_medium=post /static/app.js?b=2&a=1 /static/app.js?a=1&b=2"

count() {
  loc=$1
  shift
  miss=0
  hit=0
  for u in "$@"; do
    st=$(curl -sD - -o /dev/null "$BASE$loc$u" | tr -d '\r' | grep -i '^x-cache-status:' | awk '{print $2}' | tail -1)
    if [ "$st" = "MISS" ]; then miss=$((miss + 1)); else hit=$((hit + 1)); fi
  done
  echo "MISS=$miss HIT=$hit"
}

# 只取状态、键、响应体，输出用 @@@ 分隔，避免键里的 | 被误切。
probe() {
  url=$1
  hdr=${2:-}
  if [ -n "$hdr" ]; then
    full=$(curl -sD - -H "$hdr" "$url" | tr -d '\r')
  else
    full=$(curl -sD - "$url" | tr -d '\r')
  fi
  st=$(printf '%s\n' "$full" | grep -i '^x-cache-status:' | awk '{print $2}' | tail -1)
  key=$(printf '%s\n' "$full" | grep -i '^x-key:' | cut -d' ' -f2- | tail -1)
  body=$(printf '%s\n' "$full" | tail -1)
  printf '%s@@@%s@@@%s\n' "$st" "$key" "$body"
}

show() {
  out=$(probe "$@")
  st=${out%%@@@*}
  rest=${out#*@@@}
  key=${rest%%@@@*}
  body=${rest#*@@@}
  printf 'status=%-5s key=%-52s body=%s\n' "$st" "$key" "$body"
}

echo "\n== A 整串 query 入键（/raw/）：同一份文件五种链接 =="
printf '%s' 'round1  ' && count /raw/ $URLS
printf '%s' 'round2  ' && count /raw/ $URLS
show "$BASE/raw/static/app.js?utm_source=wechat"
show "$BASE/raw/static/app.js?b=2&a=1"

echo "\n== B 规范化后入键（/norm/）：同样五种链接 =="
printf '%s' 'round1  ' && count /norm/ $URLS
printf '%s' 'round2  ' && count /norm/ $URLS
show "$BASE/norm/static/app.js?utm_source=wechat"
show "$BASE/norm/static/app.js?b=2&a=1"

echo "\n== C 键少一个维度（/nover/）：v=1 先到，v=2 后到 =="
printf '%s' 'v=1  ' && show "$BASE/nover/static/app.js?v=1"
printf '%s' 'v=2  ' && show "$BASE/nover/static/app.js?v=2"

echo "\n== D 键不含压缩能力（/novary/）：gzip 先到，br 后到 =="
printf '%s' 'gzip  ' && show "$BASE/novary/static/app.js" "Accept-Encoding: gzip"
printf '%s' 'br    ' && show "$BASE/novary/static/app.js" "Accept-Encoding: br"

echo "\n== E 正例（/vary/）：把 Accept-Encoding 入键 =="
printf '%s' 'gzip  ' && show "$BASE/vary/static/app.js" "Accept-Encoding: gzip"
printf '%s' 'br    ' && show "$BASE/vary/static/app.js" "Accept-Encoding: br"

echo "\n== F 回退到正确的键（/norm/）：保留 v，v=2 重新取到正确内容 =="
printf '%s' 'v=2   ' && show "$BASE/norm/static/app.js?v=2"

echo "\n== G 因人而异的响应（/private/）：private 不进公共缓存 =="
printf '%s' 'alice ' && show "$BASE/private/order" "X-User: alice"
printf '%s' 'bob   ' && show "$BASE/private/order" "X-User: bob"

if [ "${KEEP:-0}" = "1" ]; then
  echo "\nKEEP=1: 自建容器 $NAME 保留；未删除远程任何内容"
else
  docker rm -f "$NAME" >/dev/null
  echo "\ncleanup: removed local container $NAME"
fi

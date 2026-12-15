#!/bin/bash
# 8.11 生产版：Nginx 1.27.5-alpine + gorilla/websocket v1.5.3，本机与远程同一脚本。
# 结束只删本次自建容器；KEEP=1 可保留。
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
ARCH=$(go env GOARCH)
WORK=/tmp/luban811-prod-$ARCH
NAME=luban811-ws-$ARCH-$(date +%s)
GOOD=${PORT_GOOD:-28081}
BAD=${PORT_BAD:-28083}

http() { curl --noproxy '*' "$@"; }

mkdir -p "$WORK"
cd "$HERE"
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/ws-server" ./server
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/ws-client" ./client

docker run -d --name "$NAME" \
  -p ${GOOD}:8080 -p ${BAD}:8081 \
  -v "$HERE/nginx.conf:/etc/nginx/nginx.conf:ro" \
  -v "$HERE/start.sh:/start.sh:ro" \
  -v "$WORK/ws-server:/ws-server:ro" \
  -v "$WORK/ws-client:/ws-client:ro" \
  nginx:1.27.5-alpine sh /start.sh >/dev/null

for i in 1 2 3 4 5 6 7 8 9 10; do
  code=$(http -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${GOOD}/probe" || true)
  if [ "$code" = "404" ]; then break; fi
  sleep 1
done

echo "== 版本与镜像 =="
docker exec "$NAME" nginx -v 2>&1
echo "nginx-ports good=${GOOD} bad=${BAD}"

echo
echo "== 场景一：原始握手报文（固定 Sec-WebSocket-Key） =="
docker exec "$NAME" /ws-client raw

echo
echo "== 场景二：正常生命周期 + 半开检测 + 续传去重 =="
docker exec "$NAME" /ws-client good

echo
echo "== 失败路径一：七层代理没转发 Upgrade =="
docker exec "$NAME" /ws-client badproxy

echo
echo "== 失败路径二：握手 token 无效 =="
docker exec "$NAME" /ws-client badtoken

echo
echo "== 可退：换回正确端口与有效 token =="
docker exec "$NAME" /ws-client rollback

echo
echo "== 服务端日志（证据） =="
docker exec "$NAME" sh -c "grep -E 'HANDSHAKE 101|REPLAY|HALF_OPEN_DETECTED|UPGRADE_FAIL|WRITE_FAIL' /var/log/ws-server.log | head -20" || true

if [ "${KEEP:-0}" != "1" ]; then docker rm -f "$NAME" >/dev/null; fi

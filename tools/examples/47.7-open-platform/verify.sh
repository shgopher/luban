#!/usr/bin/env bash
# 一条命令复跑正文里的全部数字：Keycloak 25.0.6 + nginx 1.28 + 三个 Go 程序。
set -uo pipefail
cd "$(dirname "$0")"

KC_IMAGE="quay.io/keycloak/keycloak:25.0.6"
GW_IMAGE="nginx:1.28-alpine"
BIN=".bin"

step() { printf '\n########## %s ##########\n' "$1"; }
cleanup() {
  [ -n "${API_PID:-}" ] && kill "$API_PID" 2>/dev/null
  docker rm -f gw477 >/dev/null 2>&1
  docker rm -f kc477 >/dev/null 2>&1
}
trap 'cleanup 2>/dev/null' EXIT

mkdir -p "$BIN"

step "0. 环境"
go version
docker version --format 'docker {{.Server.Version}}'
echo "keycloak image: $KC_IMAGE"
echo "gateway image : $GW_IMAGE"

step "1. 起 Keycloak 25.0.6 并导入 realm"
docker rm -f kc477 >/dev/null 2>&1
docker run -d --name kc477 -p 8080:8080 \
  -e KEYCLOAK_ADMIN=admin -e KEYCLOAK_ADMIN_PASSWORD=admin-pass \
  -v "$PWD/keycloak":/opt/keycloak/data/import:ro \
  "$KC_IMAGE" start-dev --import-realm >/dev/null
for i in $(seq 1 60); do
  if curl -s --noproxy '*' -o /dev/null --max-time 2 \
      http://127.0.0.1:8080/realms/openapi/.well-known/openid-configuration; then
    echo "keycloak ready after $((i * 2))s"; break
  fi
  sleep 2
done
docker logs kc477 2>&1 | grep -E "Realm 'openapi' imported" || echo "realm import 未确认"

step "2. 编译并起平台 API（:8082）"
(cd api && go build -o "../$BIN/api" .) || exit 1
"$BIN/api" > "$BIN/api.log" 2>&1 &
API_PID=$!
for i in $(seq 1 50); do
  curl -s --noproxy '*' -o /dev/null http://127.0.0.1:8082/healthz && break
  sleep 0.2
done

step "3. 授权：授权码 + PKCE 与四条失败路径（第三方视角）"
(cd oauth && go run .) || echo "oauth 退出码非 0"

step "4. 推送：签名 / 重试 / 死信重放 / 重放拒绝"
(cd webhook && go run .) || echo "webhook 退出码非 0"

step "5. 计量的起点：nginx 1.28 网关（:8081）写访问日志"
: > gateway/api_access.log
docker rm -f gw477 >/dev/null 2>&1
docker run -d --name gw477 -p 8081:8081 \
  -v "$PWD/gateway":/etc/nginx/conf \
  "$GW_IMAGE" nginx -c /etc/nginx/conf/nginx.conf -g 'daemon off;' >/dev/null
sleep 3
curl -s --noproxy '*' -o /dev/null -w 'gateway 自检（无 key 应 401）-> %{http_code}\n' \
  -X POST http://127.0.0.1:8081/v1/orders
: > gateway/api_access.log   # 自检那一行不算进计量，从这里开始记


step "6. 造流量：正常下单 / 超时重试 / 无 key / 突发被限流"
(cd loadgen && go run .) || echo "loadgen 退出码非 0"

step "7. 只读网关日志出账单"
(cd meter && go run . ../gateway/api_access.log) || echo "meter 退出码非 0"

step "8. 应用层自己的计数（用来和网关日志对账）"
curl -s --noproxy '*' http://127.0.0.1:8082/internal/stats; echo
echo "--- api 日志（introspection 真实调用） ---"
grep -c "introspect: active=" "$BIN/api.log" || true
tail -3 "$BIN/api.log"

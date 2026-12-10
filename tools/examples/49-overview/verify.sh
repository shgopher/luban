#!/usr/bin/env bash
# 49 概论 · 生产版一键复跑：真实 Keycloak 25.0.6 + 最小资源服务器。
# 前置：Keycloak 已启动（见 README.md），Go 1.21+，python3，curl。
set -euo pipefail
cd "$(dirname "$0")"
export GOCACHE=${GOCACHE:-/tmp/luban-go-build}

B=${KEYCLOAK_URL:-http://127.0.0.1:18090}
REALM=${REALM:-iam-demo}
CLIENT=${CLIENT:-billing}
USER_NAME=${USER_NAME:-alice}
USER_PASS=${USER_PASS:-alice}
DISC="$B/realms/$REALM/.well-known/openid-configuration"
rs_run() { (cd rs && go run . "$@"); }
ADMIN_ARGS=(-admin "$B" -realm "$REALM")
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
: >"$TMP/revoked.json"

admin_token() {
  curl -sS -X POST "$B/realms/master/protocol/openid-connect/token" \
    -d grant_type=password -d client_id=admin-cli \
    -d username=admin -d password=admin |
    python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])'
}
api() { curl -sS -H "Authorization: Bearer $(admin_token)" -H 'Content-Type: application/json' "$@"; }
user_id() { api "$B/admin/realms/$REALM/users?username=$USER_NAME" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])'; }
user_token() {
  curl -sS -X POST "$B/realms/$REALM/protocol/openid-connect/token" \
    -d grant_type=password -d client_id="$CLIENT" \
    -d username="$USER_NAME" -d password="$USER_PASS" |
    python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])'
}
check() { rs_run -mode check -discovery "$DISC" -aud "$CLIENT" -token "$1" -need "$2" "${ADMIN_ARGS[@]}"; }

echo "=== 0. 准备 realm / client / 角色 / 用户 ==="
REALM=$REALM KEYCLOAK_URL=$B CLIENT=$CLIENT USER_NAME=$USER_NAME USER_PASS=$USER_PASS bash setup.sh
UID_=$(user_id)

echo
echo "=== 1. 正常请求：五关全过 ==="
TOK=$(user_token)
check "$TOK" order:read

echo
echo "=== 2. 同一个令牌，要求 order:write：第 4 关 403 ==="
check "$TOK" order:write

echo
echo "=== 3. 停用账号（权威源改了，令牌没变）：第 3 关 401 ==="
api -o /dev/null -w 'management 停用 alice: HTTP %{http_code}\n' -X PUT \
  "$B/admin/realms/$REALM/users/$UID_" -d '{"enabled":false}'
check "$TOK" order:read

echo
echo "=== 4. 重新启用，但把这个会话踢下线：第 5 关 401 ==="
api -o /dev/null -w 'management 启用 alice: HTTP %{http_code}\n' -X PUT \
  "$B/admin/realms/$REALM/users/$UID_" -d '{"enabled":true}'
SID=$(python3 - "$TOK" <<'PY'
import base64,json,sys
t=sys.argv[1].split('.')[1]
print(json.loads(base64.urlsafe_b64decode(t+'='*(-len(t)%4)))["sid"])
PY
)
printf '{"%s":true}' "$SID" >"$TMP/revoked.json"
echo "撤销表写入 sid=$SID"
rs_run -mode check -discovery "$DISC" -aud "$CLIENT" -token "$TOK" -need order:read \
  -revoked "$TMP/revoked.json" "${ADMIN_ARGS[@]}"

echo
echo "=== 5. 删除账号：第 3 关 401（权威源查不到这个人）==="
api -o /dev/null -w 'management 删除 alice: HTTP %{http_code}\n' -X DELETE \
  "$B/admin/realms/$REALM/users/$UID_"
check "$TOK" order:read

echo
echo "=== 6. 权威源本身不可用：fail-closed 503，不是放行 ==="
rs_run -mode check -discovery "$DISC" -aud "$CLIENT" -token "$TOK" -need order:read \
  -admin "http://127.0.0.1:1" -realm "$REALM" || true

echo
echo "=== 7. 两种关卡的代价：本地验签 vs 每请求查权威源 ==="
rs_run -mode bench -discovery "$DISC" -token "$TOK" -n 2000
rs_run -mode stat -admin "$B" -realm "$REALM" -n 20
echo "原理版（对称签名，纯本地）："
GOCACHE=$GOCACHE go run . | tail -2

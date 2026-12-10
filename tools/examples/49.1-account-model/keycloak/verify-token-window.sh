#!/usr/bin/env bash
# 49.1 生产版第二问：账号被禁用（离职）之后，已经签发的 access token 还活多久？
#
# 前提：Keycloak 已启动（25.0.6 + Java 21 实测），realm=acme、client=cli、user=alice 已存在
#       （verify-keycloak.sh 会建好）；Go 1.21+。
# 用法：
#   KC_URL=http://127.0.0.1:8080 bash verify-token-window.sh
#
# 它把“本地验签”和“回查”两种资源端放在一起对照：
#   - jwt-local-check.go：只验签名和 exp，不查用户状态（很多网关的默认做法）
#   - userinfo：每次回查 Keycloak，能看到用户已被禁用
set -euo pipefail
cd "$(dirname "$0")"

KC="${KC_URL:-http://127.0.0.1:8080}"
ADMIN="${KC_ADMIN:-admin}"
ADMIN_PASS="${KC_ADMIN_PASSWORD:-admin}"
REALM="${REALM:-acme}"
CLIENT="${CLIENT:-cli}"
USER_NAME="${USER_NAME:-alice}"
USER_PASS="${USER_PASS:-Passw0rd!}"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

TOKEN=$(curl -s -X POST "$KC/realms/master/protocol/openid-connect/token" \
  -d client_id=admin-cli -d username="$ADMIN" -d password="$ADMIN_PASS" -d grant_type=password \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
USER_ID=$(curl -s "$KC/admin/realms/$REALM/users?username=$USER_NAME" -H "Authorization: Bearer $TOKEN" \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)[0]["id"])')

# 起点：账号可用，确保重复跑也能复现
curl -s -o /dev/null -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":true}'

# 1. 登录，拿一对令牌
curl -s -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d scope=openid \
  -d username="$USER_NAME" -d password="$USER_PASS" -d grant_type=password > "$TMP/login.json"
python3 - "$TMP/login.json" <<'PY'
import json,sys
j=json.load(open(sys.argv[1]))
open(sys.argv[1]+".at","w").write(j["access_token"])
open(sys.argv[1]+".rt","w").write(j["refresh_token"])
print(f"access_token {len(j['access_token'])} chars | refresh_token {len(j['refresh_token'])} chars | expires_in {j['expires_in']} | scope {j.get('scope')}")
PY
AT=$(cat "$TMP/login.json.at")
RT=$(cat "$TMP/login.json.rt")

show() { # label
  echo "--- $1 ---"
  echo -n "本地验签："; KC_URL="$KC" REALM="$REALM" go run jwt-local-check.go "$AT" || true
  code=$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $AT" \
    "$KC/realms/$REALM/protocol/openid-connect/userinfo")
  echo "回查 userinfo：HTTP $code"
}

show "禁用前"

# 2. 禁用 = 离职
curl -s -o /dev/null -w 'disable user: HTTP %{http_code}\n' -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":false}'
show "禁用后"

# 3. 新登录与 refresh 立即被拒
echo '--- 禁用后新登录 ---'
curl -s -w '\nHTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d username="$USER_NAME" -d password="$USER_PASS" -d grant_type=password
echo '--- 禁用后 refresh ---'
curl -s -w '\nHTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d grant_type=refresh_token -d refresh_token="$RT"

# 4. 撤会话：踢下线
curl -s -o /dev/null -w 'admin logout: HTTP %{http_code}\n' -X POST \
  "$KC/admin/realms/$REALM/users/$USER_ID/logout" -H "Authorization: Bearer $TOKEN"
show "撤会话后"

# 5. 恢复账号可用，别把演示环境留在禁用态
curl -s -o /dev/null -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":true}'
echo "已恢复 $USER_NAME 为可用（演示环境）"

#!/usr/bin/env bash
# 49.1 生产版第二问：禁用账号之后，已经签发的令牌还活多久？
#
# 前置：Keycloak 已启动（25.0.6 实测，Java 21），管理员账号可用。
# 用法：
#   KC_URL=http://127.0.0.1:8080 bash verify-revocation.sh
#
# 本脚本不写业务数据，会重复创建 realm / client / user（已存在时返回 409）。
set -euo pipefail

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

create() { # name path body
  local code
  code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$KC$2" \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$3")
  echo "create $1: HTTP $code"
}

create realm "/admin/realms" "{\"realm\":\"$REALM\",\"enabled\":true}"
create client "/admin/realms/$REALM/clients" \
  "{\"clientId\":\"$CLIENT\",\"publicClient\":true,\"directAccessGrantsEnabled\":true,\"protocol\":\"openid-connect\"}"
create user "/admin/realms/$REALM/users" \
  "{\"username\":\"$USER_NAME\",\"enabled\":true,\"email\":\"alice@example.com\",\"emailVerified\":true,\"credentials\":[{\"type\":\"password\",\"value\":\"$USER_PASS\",\"temporary\":false}]}"

USER_ID=$(curl -s "$KC/admin/realms/$REALM/users?username=$USER_NAME" -H "Authorization: Bearer $TOKEN" \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)[0]["id"])')

# 保证起点是“可用”，重复跑也能复现
curl -s -o /dev/null -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":true}'

echo '--- 1. 登录，拿一对令牌 ---'
curl -s -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d scope=openid -d username="$USER_NAME" -d password="$USER_PASS" -d grant_type=password \
  > "$TMP/login.json"
python3 - "$TMP/login.json" <<'PY'
import json,sys
j=json.load(open(sys.argv[1]))
open(sys.argv[1]+".at","w").write(j["access_token"])
open(sys.argv[1]+".rt","w").write(j["refresh_token"])
print("access_token", len(j["access_token"]), "chars, refresh_token", len(j["refresh_token"]),
      "chars, expires_in", j["expires_in"], ", scope:", j.get("scope"))
PY

# 打印 HTTP 状态码 + 响应体，403 / 401 的区别要看得见
call() {
  local code
  code=$(curl -s -o "$TMP/body" -w '%{http_code}' "$@")
  echo "HTTP $code body: $(cat "$TMP/body")"
}

echo '--- 2. 用 access token 访问 userinfo（禁用前） ---'
call -H "Authorization: Bearer $(cat "$TMP/login.json.at")" \
  "$KC/realms/$REALM/protocol/openid-connect/userinfo"

echo '--- 3. 禁用账号 ---'
curl -s -o /dev/null -w 'disable user: HTTP %{http_code}\n' -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":false}'

echo '--- 4. 同一个 access token 再访问 userinfo（禁用后，未撤会话） ---'
call -H "Authorization: Bearer $(cat "$TMP/login.json.at")" \
  "$KC/realms/$REALM/protocol/openid-connect/userinfo"

echo '--- 5. 用 refresh token 换新 access token（禁用后，未撤会话） ---'
curl -s -o "$TMP/refresh.json" -w 'HTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d grant_type=refresh_token -d refresh_token="$(cat "$TMP/login.json.rt")"
python3 - "$TMP/refresh.json" <<'PY'
import json,sys
j=json.load(open(sys.argv[1]))
print("access_token 长度:", len(j.get("access_token","")), "| error:", j.get("error"), "|", j.get("error_description"))
PY

echo '--- 6. 管理员撤销会话（模拟“离职当天踢下线”） ---'
curl -s -o /dev/null -w 'logout user: HTTP %{http_code}\n' -X POST "$KC/admin/realms/$REALM/users/$USER_ID/logout" \
  -H "Authorization: Bearer $TOKEN"

echo '--- 7. 撤销后再用 refresh token ---'
curl -s -w '\nHTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d grant_type=refresh_token -d refresh_token="$(cat "$TMP/login.json.rt")"

echo '--- 8. 撤销后再用 access token 访问 userinfo ---'
call -H "Authorization: Bearer $(cat "$TMP/login.json.at")" \
  "$KC/realms/$REALM/protocol/openid-connect/userinfo"

echo '--- 9. 账号仍禁用时，新登录仍被拒 ---'
curl -s -w '\nHTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d username="$USER_NAME" -d password="$USER_PASS" -d grant_type=password

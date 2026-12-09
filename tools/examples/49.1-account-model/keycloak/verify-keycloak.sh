#!/usr/bin/env bash
# 49.1 落地验证：在真实 Keycloak 上把“离职当天禁用”跑一遍。
#
# 前置：Keycloak 已启动（25.0.6 实测，Java 21），管理员账号可用。
# 启动示例（本机开发模式，不能上生产）：
#   KEYCLOAK_ADMIN=admin KEYCLOAK_ADMIN_PASSWORD=admin \
#     ./bin/kc.sh start-dev --http-port 8080
# 用法：
#   KC_URL=http://127.0.0.1:8080 KC_ADMIN=admin KC_ADMIN_PASSWORD=admin bash verify-keycloak.sh
set -euo pipefail

KC="${KC_URL:-http://127.0.0.1:8080}"
ADMIN="${KC_ADMIN:-admin}"
ADMIN_PASS="${KC_ADMIN_PASSWORD:-admin}"
REALM="${REALM:-acme}"
CLIENT="${CLIENT:-cli}"
USER_NAME="${USER_NAME:-alice}"
USER_PASS="${USER_PASS:-Passw0rd!}"

TOKEN=$(curl -s -X POST "$KC/realms/master/protocol/openid-connect/token" \
  -d client_id=admin-cli -d username="$ADMIN" -d password="$ADMIN_PASS" -d grant_type=password \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
echo "admin token: ${#TOKEN} chars"

create() { # name path body
  local code
  code=$(curl -s -o /tmp/kc-resp -w '%{http_code}' -X POST "$KC$2" \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$3")
  echo "create $1: HTTP $code (409 = 已存在，可重复跑)"
}

create realm "/admin/realms" "{\"realm\":\"$REALM\",\"enabled\":true}"
create client "/admin/realms/$REALM/clients" \
  "{\"clientId\":\"$CLIENT\",\"publicClient\":true,\"directAccessGrantsEnabled\":true,\"protocol\":\"openid-connect\"}"
create user "/admin/realms/$REALM/users" \
  "{\"username\":\"$USER_NAME\",\"enabled\":true,\"firstName\":\"Alice\",\"lastName\":\"Chen\",\"email\":\"alice@example.com\",\"emailVerified\":true,\"credentials\":[{\"type\":\"password\",\"value\":\"$USER_PASS\",\"temporary\":false}]}"

USER_ID=$(curl -s "$KC/admin/realms/$REALM/users?username=$USER_NAME" -H "Authorization: Bearer $TOKEN" \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)[0]["id"])')
echo "user id: $USER_ID"

# 重复跑时先把用户恢复为可用，保证“离职前登录”这一步可复现
curl -s -o /dev/null -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":true}'

echo '--- 离职前登录 ---'
curl -s -w '\nHTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d username="$USER_NAME" -d password="$USER_PASS" -d grant_type=password \
  | python3 -c 'import sys,json; raw=sys.stdin.read().rsplit("\nHTTP ",1); j=json.loads(raw[0]); print("access_token 长度:", len(j.get("access_token","")), "| expires_in:", j.get("expires_in"), "| HTTP", raw[1].strip())'

curl -s -o /dev/null -w 'disable user: HTTP %{http_code}\n' -X PUT "$KC/admin/realms/$REALM/users/$USER_ID" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"enabled":false}'

echo '--- 离职后立刻登录 ---'
curl -s -w '\nHTTP %{http_code}\n' -X POST "$KC/realms/$REALM/protocol/openid-connect/token" \
  -d client_id="$CLIENT" -d username="$USER_NAME" -d password="$USER_PASS" -d grant_type=password

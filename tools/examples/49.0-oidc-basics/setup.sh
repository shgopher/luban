#!/usr/bin/env bash
# 49.0 生产版前置准备：在真实 Keycloak 25.0.6 上创建一次性 realm/client/user。
# 幂等：先删同名 realm 再建；只用于演示，别指向有数据的实例。
set -euo pipefail
B=${KEYCLOAK_URL:-http://127.0.0.1:18090}
ADMIN_USER=${KEYCLOAK_ADMIN:-admin}
ADMIN_PASS=${KEYCLOAK_ADMIN_PASSWORD:-admin}
REALM=${REALM:-oidc-demo}
CLIENT=${CLIENT:-webapp}
CLIENT_SECRET=${CLIENT_SECRET:-demo-secret-490}
USER_NAME=${USER_NAME:-alice}
USER_PASS=${USER_PASS:-alice}
REDIRECT=${REDIRECT:-http://localhost:9090/callback}

curl_s() { curl -s --noproxy '*' "$@"; }

TOKEN=$(curl_s -X POST "$B/realms/master/protocol/openid-connect/token" \
  -d grant_type=password -d client_id=admin-cli \
  -d username="$ADMIN_USER" -d password="$ADMIN_PASS" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
api() { curl_s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' "$@"; }

echo "== 1. 删除旧 realm（幂等）=="
curl_s -o /dev/null -w "DELETE /admin/realms/$REALM → HTTP %{http_code}\n" \
  -X DELETE "$B/admin/realms/$REALM" -H "Authorization: Bearer $TOKEN" || true

echo "== 2. 建 realm =="
api -o /dev/null -w "POST  /admin/realms → HTTP %{http_code}\n" \
  -X POST "$B/admin/realms" -d "{\"realm\":\"$REALM\",\"enabled\":true}"

echo "== 3. 建 client（机密客户端：标准授权码流程 + Basic 认证换 token）=="
api -o /dev/null -w "POST  /clients → HTTP %{http_code}\n" \
  -X POST "$B/admin/realms/$REALM/clients" \
  -d "{\"clientId\":\"$CLIENT\",\"enabled\":true,\"publicClient\":false,\"standardFlowEnabled\":true,\"directAccessGrantsEnabled\":false,\"secret\":\"$CLIENT_SECRET\",\"redirectUris\":[\"$REDIRECT\"]}"

echo "== 4. 建 user 并设密码 =="
api -o /dev/null -w "POST  /users → HTTP %{http_code}\n" \
  -X POST "$B/admin/realms/$REALM/users" \
  -d "{\"username\":\"$USER_NAME\",\"enabled\":true,\"email\":\"$USER_NAME@example.com\",\"emailVerified\":true,\"firstName\":\"Alice\",\"lastName\":\"Demo\"}"
UID_=$(api "$B/admin/realms/$REALM/users?username=$USER_NAME" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')
api -o /dev/null -w "PUT   /users/$UID_/reset-password → HTTP %{http_code}\n" \
  -X PUT "$B/admin/realms/$REALM/users/$UID_/reset-password" \
  -d "{\"type\":\"password\",\"value\":\"$USER_PASS\",\"temporary\":false}"

echo "== 5. discovery（客户端据此找端点，不写死 URL）=="
curl_s "$B/realms/$REALM/.well-known/openid-configuration" |
  python3 -c 'import json,sys; d=json.load(sys.stdin); [print(f"  {k}: {d[k]}") for k in ["issuer","authorization_endpoint","token_endpoint","jwks_uri","userinfo_endpoint"]]'
echo "user_id=$UID_"

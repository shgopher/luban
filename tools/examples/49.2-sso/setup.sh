#!/usr/bin/env bash
# 在真实 Keycloak 上准备一个一次性 demo realm。
# 只用于本机演示：脚本会删除同名 realm，别指向有数据的实例。
set -euo pipefail

B=${KEYCLOAK_URL:-http://127.0.0.1:18080}
ADMIN_USER=${KEYCLOAK_ADMIN:-admin}
ADMIN_PASS=${KEYCLOAK_ADMIN_PASSWORD:-admin}
REALM=${REALM:-sso-demo}
CLIENT=${CLIENT:-billing}
USER_NAME=${USER_NAME:-alice}
USER_PASS=${USER_PASS:-alice}

admin_token() {
  curl -sS -X POST "$B/realms/master/protocol/openid-connect/token" \
    -d grant_type=password -d client_id=admin-cli \
    -d "username=$ADMIN_USER" -d "password=$ADMIN_PASS" |
    python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])'
}

TOKEN=$(admin_token)
api() {
  curl -sS -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' "$@"
}

# 幂等：先删后建，保证 kid / 用户 / 客户端都是干净的
curl -sS -o /dev/null -X DELETE "$B/admin/realms/$REALM" -H "Authorization: Bearer $TOKEN" || true

api -o /dev/null -w 'create realm: %{http_code}\n' -X POST "$B/admin/realms" \
  -d "{\"realm\":\"$REALM\",\"enabled\":true}"

api -o /dev/null -w 'create client: %{http_code}\n' -X POST "$B/admin/realms/$REALM/clients" \
  -d "{\"clientId\":\"$CLIENT\",\"enabled\":true,\"publicClient\":true,\"directAccessGrantsEnabled\":true,\"standardFlowEnabled\":true,\"redirectUris\":[\"http://localhost:18081/callback\"],\"attributes\":{\"pkce.code.challenge.method\":\"S256\"}}"

api -o /dev/null -w 'create user: %{http_code}\n' -X POST "$B/admin/realms/$REALM/users" \
  -d "{\"username\":\"$USER_NAME\",\"enabled\":true,\"email\":\"$USER_NAME@example.com\",\"emailVerified\":true,\"firstName\":\"Alice\",\"lastName\":\"Demo\"}"

USER_ID=$(api "$B/admin/realms/$REALM/users?username=$USER_NAME" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')
api -o /dev/null -w 'set password: %{http_code}\n' -X PUT \
  "$B/admin/realms/$REALM/users/$USER_ID/reset-password" \
  -d "{\"type\":\"password\",\"value\":\"$USER_PASS\",\"temporary\":false}"

echo
echo "discovery:"
curl -sS "$B/realms/$REALM/.well-known/openid-configuration" |
  python3 -c 'import json,sys; d=json.load(sys.stdin); print({k:d[k] for k in ["issuer","authorization_endpoint","token_endpoint","jwks_uri"]})'

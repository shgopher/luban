#!/usr/bin/env bash
# 49 概论 · 生产版：在真实 Keycloak 上准备一个一次性 realm。
# 前置：Keycloak 25.0.6 已在 $KEYCLOAK_URL 启动（见 README.md）。
# 注意：脚本会先删除同名 realm，别指向有数据的实例。
set -euo pipefail

B=${KEYCLOAK_URL:-http://127.0.0.1:18090}
ADMIN_USER=${KEYCLOAK_ADMIN:-admin}
ADMIN_PASS=${KEYCLOAK_ADMIN_PASSWORD:-admin}
REALM=${REALM:-iam-demo}
CLIENT=${CLIENT:-billing}
USER_NAME=${USER_NAME:-alice}
USER_PASS=${USER_PASS:-alice}

TOKEN=$(curl -sS -X POST "$B/realms/master/protocol/openid-connect/token" \
  -d grant_type=password -d client_id=admin-cli \
  -d "username=$ADMIN_USER" -d "password=$ADMIN_PASS" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')

api() { curl -sS -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' "$@"; }

curl -sS -o /dev/null -X DELETE "$B/admin/realms/$REALM" -H "Authorization: Bearer $TOKEN" || true

api -o /dev/null -w 'realm:   %{http_code}\n' -X POST "$B/admin/realms" \
  -d "{\"realm\":\"$REALM\",\"enabled\":true}"

# 直接访问授权（password 换 token）只为让脚本能一键跑；真实前端用授权码 + PKCE（见 49.2）。
api -o /dev/null -w 'client:  %{http_code}\n' -X POST "$B/admin/realms/$REALM/clients" \
  -d "{\"clientId\":\"$CLIENT\",\"enabled\":true,\"publicClient\":true,\"directAccessGrantsEnabled\":true,\"protocolMappers\":[{\"name\":\"aud-billing\",\"protocol\":\"openid-connect\",\"protocolMapper\":\"oidc-audience-mapper\",\"config\":{\"included.client.audience\":\"$CLIENT\",\"access.token.claim\":\"true\",\"id.token.claim\":\"false\"}}]}"

api -o /dev/null -w 'role:    %{http_code}\n' -X POST "$B/admin/realms/$REALM/roles" \
  -d '{"name":"order-reader","description":"只能读订单"}'

api -o /dev/null -w 'user:    %{http_code}\n' -X POST "$B/admin/realms/$REALM/users" \
  -d "{\"username\":\"$USER_NAME\",\"enabled\":true,\"email\":\"$USER_NAME@example.com\",\"emailVerified\":true,\"firstName\":\"Alice\",\"lastName\":\"Demo\"}"

UID_=$(api "$B/admin/realms/$REALM/users?username=$USER_NAME" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')

api -o /dev/null -w 'pass:    %{http_code}\n' -X PUT \
  "$B/admin/realms/$REALM/users/$UID_/reset-password" \
  -d "{\"type\":\"password\",\"value\":\"$USER_PASS\",\"temporary\":false}"

# 角色映射要提交角色的完整表示（含 id），只给 name 会 404。
ROLE=$(api "$B/admin/realms/$REALM/roles/order-reader")
api -o /dev/null -w 'grant:   %{http_code}\n' -X POST \
  "$B/admin/realms/$REALM/users/$UID_/role-mappings/realm" -d "[$ROLE]"

echo "user_id=$UID_"

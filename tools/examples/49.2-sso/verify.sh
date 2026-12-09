#!/usr/bin/env bash
# 49.2 生产版示例的一键复跑：真实 Keycloak + Go RP。
# 前置：Keycloak 已启动（见 README），Go 1.21+，python3。
set -euo pipefail

cd "$(dirname "$0")"
export GOCACHE=${GOCACHE:-/tmp/luban-go-build}

B=${KEYCLOAK_URL:-http://127.0.0.1:18080}
REALM=${REALM:-sso-demo}
DISCOVERY="$B/realms/$REALM/.well-known/openid-configuration"
run_rp() { (cd rp && go run . "$@"); }

TOKEN_FILE=$(mktemp -t sso-token-XXXXXX.json)
trap 'rm -f "$TOKEN_FILE"' EXIT

echo "=== 0. 准备 realm / client / 用户 ==="
REALM=$REALM KEYCLOAK_URL=$B bash setup.sh

echo
echo "=== 1. 真实授权码 + PKCE 换 id_token ==="
KEYCLOAK_URL=$B REALM=$REALM bash pkce.sh >"$TOKEN_FILE"
python3 - "$TOKEN_FILE" <<'PY'
import json,sys,base64
d=json.load(open(sys.argv[1])); t=d["id_token"]; h=t.split(".")[0]
head=json.loads(base64.urlsafe_b64decode(h+"="*(-len(h)%4)))
print(f"id_token {len(t)} 字节，kid={head['kid']}，expires_in={d['expires_in']}s")
PY

echo
echo "=== 2. 生产版 RP 验这个 id_token（iss/aud/nonce/exp/签名）==="
TOKEN=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["id_token"])' "$TOKEN_FILE")
run_rp -mode verify -discovery "$DISCOVERY" -aud billing -nonce n-49-2 -token "$TOKEN"

echo
echo "=== 3. 只按 TTL 缓存的 RP：轮换后新登录 401（naive）==="
run_rp -mode naive -discovery "$DISCOVERY" -aud billing

echo
echo "=== 4. 修复版：未知 kid 触发一次刷新 ==="
run_rp -mode demo -discovery "$DISCOVERY" -aud billing

echo
echo "=== 5. JWKS 端点挂掉：缓存过期后继续用旧键（stale-while-error）==="
run_rp -mode stale -discovery "$DISCOVERY" -aud billing -token "$TOKEN" -ttl 2s

echo
echo "=== 6. 冷启动 + JWKS 不可用：fail-closed ==="
set +e
run_rp -mode cold -discovery "$DISCOVERY"
CODE=$?
set -e
echo "退出码：$CODE（预期 1）"

echo
echo "=== 7. 本地验签 vs 每次拉 JWKS 的代价 ==="
run_rp -mode bench -discovery "$DISCOVERY" -aud billing -token "$TOKEN" -n 5000

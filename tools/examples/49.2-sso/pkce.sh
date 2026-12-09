#!/usr/bin/env bash
# 真实授权码 + PKCE 流程（curl 版），把换到的 token JSON 打到 stdout，过程信息打到 stderr。
# 只用于本机演示：redirect_uri 指向 localhost:18081/callback，不要求该端口真的在监听。
set -euo pipefail

B=${KEYCLOAK_URL:-http://127.0.0.1:18080}
REALM=${REALM:-sso-demo}
CLIENT=${CLIENT:-billing}
USER_NAME=${USER_NAME:-alice}
USER_PASS=${USER_PASS:-alice}
STATE=${STATE:-st-49-2}
NONCE=${NONCE:-n-49-2}
REDIRECT_URI=${REDIRECT_URI:-http://localhost:18081/callback}

TMP=$(mktemp -d -t sso-pkce-XXXXXX)
trap 'rm -rf "$TMP"' EXIT

read -r VERIFIER CHALLENGE < <(python3 - <<'PY'
import hashlib, base64, secrets
v = base64.urlsafe_b64encode(secrets.token_bytes(32)).rstrip(b"=").decode()
c = base64.urlsafe_b64encode(hashlib.sha256(v.encode()).digest()).rstrip(b"=").decode()
print(v, c)
PY
)
echo "PKCE verifier=$VERIFIER" >&2
echo "PKCE challenge=$CHALLENGE" >&2

ENC_REDIRECT=$(python3 -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.argv[1], safe=""))' "$REDIRECT_URI")
AUTH="$B/realms/$REALM/protocol/openid-connect/auth?response_type=code&client_id=$CLIENT&redirect_uri=$ENC_REDIRECT&scope=openid&state=$STATE&nonce=$NONCE&code_challenge=$CHALLENGE&code_challenge_method=S256"

curl -sS -c "$TMP/cookies.txt" -b "$TMP/cookies.txt" "$AUTH" -o "$TMP/login.html"
ACTION=$(python3 - "$TMP/login.html" <<'PY'
import html, re, sys
s = open(sys.argv[1], encoding="utf-8").read()
m = re.search(r'<form[^>]*action="([^"]+)"', s)
if not m:
    sys.exit("登录页里没有 form action")
print(html.unescape(m.group(1)))
PY
)

curl -sS -c "$TMP/cookies.txt" -b "$TMP/cookies.txt" -D "$TMP/headers.txt" -o /dev/null \
  -X POST "$ACTION" \
  --data-urlencode "username=$USER_NAME" --data-urlencode "password=$USER_PASS" \
  --data-urlencode 'credentialId='

LOC=$(grep -i '^location:' "$TMP/headers.txt" | sed 's/Location: //I' | tr -d '\r')
read -r GOT_STATE CODE < <(python3 - "$LOC" <<'PY'
import sys, urllib.parse
q = urllib.parse.parse_qs(urllib.parse.urlparse(sys.argv[1]).query)
print(q.get("state", [""])[0], q.get("code", [""])[0])
PY
)
[ "$GOT_STATE" = "$STATE" ] || { echo "state 不匹配：$GOT_STATE" >&2; exit 1; }
echo "回调拿到的 state=$GOT_STATE，code 长度=${#CODE}" >&2

curl -sS -X POST "$B/realms/$REALM/protocol/openid-connect/token" \
  -d grant_type=authorization_code -d "code=$CODE" -d "client_id=$CLIENT" \
  -d "redirect_uri=$REDIRECT_URI" -d "code_verifier=$VERIFIER" > "$TMP/token.json"

echo "同一 code 第二次兑换（预期失败）：" >&2
curl -sS -w ' http=%{http_code}\n' -X POST "$B/realms/$REALM/protocol/openid-connect/token" \
  -d grant_type=authorization_code -d "code=$CODE" -d "client_id=$CLIENT" \
  -d "redirect_uri=$REDIRECT_URI" -d "code_verifier=$VERIFIER" >&2

cat "$TMP/token.json"

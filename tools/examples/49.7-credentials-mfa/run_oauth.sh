#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:$PATH
cd "$(dirname "$0")"
go build -o /tmp/oauth_demo ./oauth_demo
/tmp/oauth_demo > /tmp/oauth_demo.log 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null || true' EXIT
for i in $(seq 1 30); do curl --noproxy '*' -sS http://127.0.0.1:18090/protected >/dev/null 2>&1 && break; sleep 0.2; done
B=http://127.0.0.1:18090

echo "=== OAuth2 客户端凭证（client_credentials） ==="
echo "--- 正确 client_id/client_secret ---"
RESP=$(curl --noproxy '*' -sS -u 'billing-service:s3cret' -X POST "$B/token" -d 'grant_type=client_credentials&scope=orders:read')
echo "$RESP"
TOKEN=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["access_token"])' "$RESP")
echo -n "带 token 访问 /protected："; curl --noproxy '*' -sS -w ' [HTTP %{http_code}]\n' -H "Authorization: Bearer $TOKEN" "$B/protected"
echo "--- 错误 secret ---"
curl --noproxy '*' -sS -w '\nHTTP %{http_code}\n' -u 'billing-service:wrong' -X POST "$B/token" -d 'grant_type=client_credentials'
echo "--- 不带 token 访问 /protected ---"
curl --noproxy '*' -sS -w ' [HTTP %{http_code}]\n' "$B/protected"

echo
echo "=== OAuth2 设备授权流程（RFC 8628 device_code） ==="
echo "--- 1) 设备端申请 device_code / user_code ---"
DA=$(curl --noproxy '*' -sS -X POST "$B/device_authorization" -d 'client_id=billing-service&scope=orders:read')
echo "$DA"
DEVICE_CODE=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["device_code"])' "$DA")
USER_CODE=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["user_code"])' "$DA")
echo "--- 2) 用户还没批准时轮询 token（预期 authorization_pending） ---"
echo -n "HTTP "; curl --noproxy '*' -sS -o /tmp/oa_body.txt -w '%{http_code} ' -X POST "$B/token" -d "grant_type=urn:ietf:params:oauth:grant-type:device_code&device_code=$DEVICE_CODE&client_id=billing-service"; cat /tmp/oa_body.txt; echo
echo "--- 3) 用户在浏览器输入 user_code 并批准 ---"
curl --noproxy '*' -sS -X POST "$B/activate" -d "user_code=$USER_CODE&action=approve"; echo
echo "--- 4) 再轮询 token（预期拿到 access_token） ---"
TOK2=$(curl --noproxy '*' -sS -X POST "$B/token" -d "grant_type=urn:ietf:params:oauth:grant-type:device_code&device_code=$DEVICE_CODE&client_id=billing-service")
echo "$TOK2"
T2=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["access_token"])' "$TOK2")
echo -n "带 token 访问 /protected："; curl --noproxy '*' -sS -w ' [HTTP %{http_code}]\n' -H "Authorization: Bearer $T2" "$B/protected"
echo "--- 5) 同一个 device_code 再换一次（预期 invalid_grant） ---"
echo -n "HTTP "; curl --noproxy '*' -sS -o /tmp/oa_body.txt -w '%{http_code} ' -X POST "$B/token" -d "grant_type=urn:ietf:params:oauth:grant-type:device_code&device_code=$DEVICE_CODE&client_id=billing-service"; cat /tmp/oa_body.txt; echo

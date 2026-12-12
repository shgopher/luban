#!/usr/bin/env bash
# 49.0 三条真实失败路径：授权码一次性、client_secret 错、redirect_uri 不匹配
set -uo pipefail
cd /root/oidc490-lab
B=http://127.0.0.1:18090
R=$B/realms/oidc-demo/protocol/openid-connect
REDIRECT=http://localhost:9090/callback
CODE=$(python3 -c "import urllib.parse; print(urllib.parse.parse_qs(urllib.parse.urlparse(open('callback.txt').read().strip()).query)['code'][0])")

echo "== 失败路径 A：同一个 code 换第二次（授权码一次性）=="
curl -s --noproxy '*' -o /dev/null -w "  第二次兑换 → HTTP %{http_code}\n" \
  -u webapp:demo-secret-490 -d grant_type=authorization_code -d code="$CODE" \
  -d redirect_uri="$REDIRECT" "$R/token"
curl -s --noproxy '*' -u webapp:demo-secret-490 -d grant_type=authorization_code \
  -d code="$CODE" -d redirect_uri="$REDIRECT" "$R/token" | sed 's/^/  IdP 原话: /'

echo
echo "== 失败路径 B：client_secret 错（换一个新 code，用错 secret）=="
# 先重新走一遍登录拿新 code
STATE=st-fail-b
curl -s --noproxy '*' -c jar2.txt -o login2.html "$R/auth?response_type=code&client_id=webapp&redirect_uri=$(python3 -c 'import urllib.parse,sys; print(urllib.parse.quote(sys.argv[1],safe=""))' "$REDIRECT")&scope=openid&state=$STATE&nonce=no-fail-b"
ACTION=$(python3 -c "
import re,html
s=open('login2.html').read()
m=re.search(r'<form[^>]*action=\"([^\"]+)\"',s)
print(html.unescape(m.group(1)))
")
LOC2=$(curl -s --noproxy '*' -b jar2.txt -c jar2.txt -o /dev/null -w '%{redirect_url}' -d username=alice -d password=alice "$ACTION")
CODE2=$(python3 -c "import urllib.parse,sys; print(urllib.parse.parse_qs(urllib.parse.urlparse(sys.argv[1]).query)['code'][0])" "$LOC2")
echo "  新 code 拿到：${CODE2:0:12}…（这次是自证的 secret 错，不是 code 错）"
curl -s --noproxy '*' -o /dev/null -w "  错误 secret 兑换 → HTTP %{http_code}\n" \
  -u webapp:WRONG-secret -d grant_type=authorization_code -d code="$CODE2" \
  -d redirect_uri="$REDIRECT" "$R/token"
curl -s --noproxy '*' -u webapp:WRONG-secret -d grant_type=authorization_code \
  -d code="$CODE2" -d redirect_uri="$REDIRECT" "$R/token" | sed 's/^/  IdP 原话: /'

echo
echo "== 失败路径 C：redirect_uri 不匹配（用新 code 但换一个未登记的回调地址）=="
curl -s --noproxy '*' -o /dev/null -w "  redirect_uri 错 → HTTP %{http_code}\n" \
  -u webapp:demo-secret-490 -d grant_type=authorization_code -d code="$CODE2" \
  -d redirect_uri=http://localhost:9090/other "$R/token"
curl -s --noproxy '*' -u webapp:demo-secret-490 -d grant_type=authorization_code \
  -d code="$CODE2" -d redirect_uri=http://localhost:9090/other "$R/token" | sed 's/^/  IdP 原话: /'

echo
echo "== 失败路径 D：篡改 id_token 一个字节（验签必失败）=="
python3 -c "
import json,base64
d=json.load(open('tokens.json'))
idt=d['id_token']
p=idt.split('.')
# 改载荷里 sub 的首字符（解码→改→重编码），签名不动
raw=base64.urlsafe_b64decode(p[1]+'='*(-len(p[1])%4))
c=json.loads(raw); c['sub']='ffffffff-'+c['sub'][9:]
newp1=base64.urlsafe_b64encode(json.dumps(c,separators=(',',':')).encode()).rstrip(b'=').decode()
open('tampered.txt','w').write(p[0]+'.'+newp1+'.'+p[2])
print('  已把载荷里的 sub 改掉，签名段原样保留')
"
cp tokens.json tokens.bak.json
python3 -c "
import json
d=json.load(open('tokens.json'))
d['id_token']=open('tampered.txt').read().strip()
json.dump(d,open('tokens.json','w'))
"
/opt/go1.27.1/bin/go run verify.go || true
cp tokens.bak.json tokens.json

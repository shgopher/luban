#!/usr/bin/env bash
# 用法：./probe.sh <容器名> <主机端口> <标签>
# 在远程 Linux 上执行；只发 8 个固定请求，并从 ModSecurity 审计日志抽出命中规则号。
set -u
NAME="$1"
PORT="$2"
LABEL="$3"

printf '== %s ==\n' "$LABEL"
while IFS='|' read -r id q; do
  code=$(curl -s --noproxy '*' -o /dev/null -w '%{http_code}' \
    -H 'Host: waf.luban.test' -H "X-Req-Id: ${id}" \
    "http://127.0.0.1:${PORT}/?q=${q}")
  printf 'id=%s code=%s\n' "$id" "$code"
done <<'EOF'
B1|O%27Reilly
B2|42
B3|hello%20world
B4|app.css
A1|%3Cscript%3Ealert(1)%3C/script%3E
A2|1%27%20OR%201%3D1
A3|..%2F..%2Fetc%2Fpasswd
A4|%3CScRiPt%3Ealert(1)%3C%2FScRiPt%3E
EOF

printf -- '-- alerts --\n'
docker logs "$NAME" 2>&1 | python3 -c '
import json, sys
seen = set()
for line in sys.stdin:
    line = line.strip()
    if not line.startswith("{"):
        continue
    try:
        tx = json.loads(line)["transaction"]
    except Exception:
        continue
    rid = tx.get("request", {}).get("headers", {}).get("X-Req-Id")
    if not rid or rid in seen:
        continue
    seen.add(rid)
    ids = []
    for msg in tx.get("messages", []):
        rule = str(msg.get("details", {}).get("ruleId", ""))
        if rule and rule not in ids:
            ids.append(rule)
    print("id=%s rules=%s" % (rid, ",".join(ids) if ids else "-"))
'

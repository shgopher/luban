#!/bin/bash
set -eu
cd "$(dirname "$0")"
/opt/homebrew/bin/go build -o /tmp/luban-38.13-server .
LOG=/tmp/luban-38.13-audit.log
rm -f "$LOG" "$LOG.bak"
PORT=18092 AUDIT_FILE="$LOG" /tmp/luban-38.13-server >/tmp/luban-38.13.log 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null || true; rm -f "$LOG" "$LOG.bak" /tmp/luban-38.13-*' EXIT
for i in $(seq 1 20); do curl -sS http://127.0.0.1:18092/verify >/dev/null 2>&1 && break; sleep 0.1; done

post() { curl -sS -X POST http://127.0.0.1:18092/events -H 'Content-Type: application/json' -d "$1" >/dev/null; }
echo "== 1. 写入 5 条审计事件，再校验哈希链 =="
post '{"actor":"alice","action":"login","object":"session","result":"fail"}'
post '{"actor":"alice","action":"login","object":"session","result":"fail"}'
post '{"actor":"alice","action":"login","object":"session","result":"fail"}'
post '{"actor":"bob","action":"order.update","object":"order:1001","result":"ok"}'
post '{"actor":"alice","action":"login","object":"session","result":"ok"}'
curl -sS http://127.0.0.1:18092/verify

echo "== 2. 检测：同一 actor 失败登录 >=3 次 =="
curl -sS http://127.0.0.1:18092/detect

echo "== 3. 漏洞 SLA =="
curl -sS http://127.0.0.1:18092/vulns

echo "== 4. 失败路径：篡改审计日志第 2 条 result（fail→ok）=="
cp "$LOG" "$LOG.bak"
sed -i '' '2s/"result":"fail"/"result":"ok"/' "$LOG"
curl -sS -i http://127.0.0.1:18092/verify | sed -n '1,6p'

echo "== 5. 回滚：从备份恢复审计文件后再校验 =="
cp "$LOG.bak" "$LOG"
curl -sS http://127.0.0.1:18092/verify
kill $PID 2>/dev/null || true

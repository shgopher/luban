#!/bin/sh
# 在容器内一次跑完所有场景，结果写入 /tmp/run-all.txt。用 docker exec -d 后台运行。
cd /work
OUT=/tmp/run-all.txt
: > "$OUT"
PORT=3210

health() {
  i=0
  while [ $i -lt 40 ]; do
    node -e "require('http').get('http://127.0.0.1:$PORT/api/orders/0',r=>process.exit(0)).on('error',()=>process.exit(1))" >/dev/null 2>&1 && return 0
    i=$((i+1)); sleep 0.1
  done
  return 1
}
start() { BREAK_BACKEND="$1" PORT=$PORT node app/server.js >/tmp/srv.log 2>&1 & SRVPID=$!; health; }
stop()  { [ -n "${SRVPID:-}" ] && kill "$SRVPID" 2>/dev/null; SRVPID=""; sleep 0.3; }

echo "node=$(node --version) playwright=$(npx playwright --version)" >> "$OUT"

rm -rf test-results

# 场景1：正常后端 + 稳定版 → 绿
start 0
echo "===== 场景1 稳定版+正常后端 (expect 0) =====" >> "$OUT"
BASE_URL=http://127.0.0.1:$PORT npx playwright test tests/buy.spec.js --reporter=line >>"$OUT" 2>&1
echo "EXIT=$?" >> "$OUT"
stop

# 场景2：正常后端 + 脆弱版 + v2改版 → 红
start 0
echo "===== 场景2 脆弱版+前端改版v2 (expect 1) =====" >> "$OUT"
BASE_URL=http://127.0.0.1:$PORT E2E_V2=1 npx playwright test tests/brittle.spec.js --reporter=line >>"$OUT" 2>&1
echo "EXIT=$?" >> "$OUT"
stop

# 场景3：后端故障 + 稳定版 → 红（后端断言抓假阳性）
start 1
echo "===== 场景3 稳定版+后端故障 (expect 1) =====" >> "$OUT"
BASE_URL=http://127.0.0.1:$PORT npx playwright test tests/buy.spec.js --reporter=line >>"$OUT" 2>&1
echo "EXIT=$?" >> "$OUT"

# 场景4：后端故障 + 脆弱版 → 绿（假阳性演示）
echo "===== 场景4 脆弱版+后端故障 (expect 0 假阳性) =====" >> "$OUT"
BASE_URL=http://127.0.0.1:$PORT npx playwright test tests/brittle.spec.js --reporter=line >>"$OUT" 2>&1
echo "EXIT=$?" >> "$OUT"

# 可退：--grep 隔离，只跑稳定主链路（后端仍故障，退出1是预期——展示的是"能单独挑用例"）
echo "===== 可退 --grep 只跑主链路 =====" >> "$OUT"
BASE_URL=http://127.0.0.1:$PORT npx playwright test --grep '主链路' --reporter=line >>"$OUT" 2>&1
echo "EXIT=$?" >> "$OUT"
stop

echo "===== trace 产物 =====" >> "$OUT"
find /work/test-results -name trace.zip 2>/dev/null | sed 's#/work/##' | head -5 >> "$OUT"
echo "ALL_DONE" >> "$OUT"

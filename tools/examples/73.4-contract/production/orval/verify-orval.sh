#!/usr/bin/env bash
# 在 node:22-bookworm-slim 容器里运行：
#   docker run --rm -v $PWD/production:/src -w /src/orval node:22-bookworm-slim bash verify-orval.sh
set -u
node -v
npm -v
rm -rf /tmp/p && cp -r /src /tmp/p
cd /tmp/p/orval || exit 1
npm install --no-audit --no-fund >/tmp/npm.log 2>&1 && echo "NPM_OK" || { tail -20 /tmp/npm.log; exit 1; }
npx orval --config orval.config.ts >/tmp/gen1.log 2>&1 && echo "GEN1_OK" || { cat /tmp/gen1.log; exit 1; }
echo "=== FILES ==="
find src/api/generated -type f | sort
echo "=== SHA256 ==="
sha256sum src/api/generated/orders.ts src/api/generated/model/*.ts
cp -r src/api/generated /tmp/gen1
npx orval --config orval.config.ts >/tmp/gen2.log 2>&1
diff -r /tmp/gen1 src/api/generated >/tmp/d1.log 2>&1
echo "DIFF_TWICE_RC=$?"
# 改 spec：给 Order 加一个可选字段 note，再生成一次
node - <<'JS'
const fs = require('fs');
const p = '../openapi/v1.json';
const j = JSON.parse(fs.readFileSync(p, 'utf8'));
j.components.schemas.Order.properties.note = { type: 'string' };
fs.writeFileSync(p, JSON.stringify(j, null, 2));
JS
npx orval --config orval.config.ts >/tmp/gen3.log 2>&1
diff -rq /tmp/gen1 src/api/generated >/tmp/d2.log 2>&1
echo "DIFF_SPEC_CHANGE_RC=$?"
cat /tmp/d2.log
echo "=== GENERATED ORDER TYPE ==="
cat src/api/generated/model/order.ts 2>/dev/null || find src/api/generated -name '*.ts' | head -5 | xargs -I{} sh -c 'echo --- {}; cat {}'
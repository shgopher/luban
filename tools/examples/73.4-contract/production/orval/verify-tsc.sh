#!/usr/bin/env bash
# 用真实 tsc 验证：生成物更新后，旧代码哪里编译不过。
# 运行：docker run --rm -v $PWD/production:/src -w /src/orval node:22-bookworm-slim bash verify-tsc.sh
set -u
rm -rf /tmp/p && cp -r /src /tmp/p
cd /tmp/p/orval || exit 1
npm install --no-audit --no-fund >/tmp/npm.log 2>&1 || { tail -20 /tmp/npm.log; exit 1; }
echo "tsc version: $(npx tsc -v)"

make_drift_amount() {
  cat > src/drift.ts <<'TS'
import type { Order } from './api/generated/model/order';
export function show(order: Order): string {
  return order.amount.toFixed(2); // v1 时 amount 是 number；v2 生成物里变成 string
}
TS
}
make_drift_enum_narrow() {
  cat > src/drift.ts <<'TS'
import type { Order } from './api/generated/model/order';
export function isShipped(order: Order): boolean {
  return order.status === 'shipped'; // v2 生成物里 'shipped' 已被删掉
}
TS
}
make_drift_enum_add() {
  cat > src/drift.ts <<'TS'
import type { OrderStatus } from './api/generated/model/orderStatus';
export function label(status: OrderStatus): string {
  switch (status) {
    case 'pending': return '待支付';
    case 'paid': return '已支付';
    case 'shipped': return '已发货';
    default: {
      const _never: never = status; // v2 新增 refunded，穷举失败
      return _never;
    }
  }
}
TS
}

run_case() {
  local name="$1" spec="$2" gen="$3"
  echo "=== CASE: $name (spec=$(basename "$spec")) ==="
  cp "$spec" ../openapi/v1.json
  rm -rf src/api/generated && mkdir -p src/api/generated
  npx orval --config orval.config.ts >/tmp/gen.log 2>&1 || { cat /tmp/gen.log; return; }
  echo "--- generated OrderStatus ---"
  cat src/api/generated/model/orderStatus.ts | sed -n '1,40p'
  "$gen"
  npx tsc --noEmit 2>&1
  echo "TSC_EXIT=$?"
}

# 0. 基线：v1 生成物 + 按 v1 写的代码，应通过
cp /src/openapi/v1.json ../openapi/v1.json
rm -rf src/api/generated && mkdir -p src/api/generated
npx orval --config orval.config.ts >/tmp/gen.log 2>&1
make_drift_amount
echo "=== CASE: baseline v1（amount 为 number） ==="
npx tsc --noEmit 2>&1
echo "TSC_EXIT=$?"

run_case "类型漂移 amount number -> string" /src/openapi/v2-breaking.json make_drift_amount
run_case "枚举收窄 shipped 被删" /src/openapi/v2-breaking.json make_drift_enum_narrow
run_case "枚举新增 refunded" /src/openapi/v2-compatible.json make_drift_enum_add
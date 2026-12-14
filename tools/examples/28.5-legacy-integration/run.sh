#!/usr/bin/env bash
# 一键复跑：原理版 + 生产版三服务 + 双跑对账 + 两条失败路径 + lint + 配置检查。
# 用法：bash run.sh [linux]   （参数只用于 README 标记回显环境，脚本本身不区分平台）
set -u
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR" || exit 1

GW="/tmp/luban285-gw-$$"
CFG="/tmp/luban285-route-$$.json"
GWLOG="/tmp/luban285-gwlog-$$.txt"
go build -o "$GW" ./production || exit 1

LEGACY="${LEGACY_ADDR:-127.0.0.1:38085}"
NEW="${NEW_ADDR:-127.0.0.1:38086}"
GATEWAY="${GATEWAY_ADDR:-127.0.0.1:38087}"
pids=()
cleanup() {
  for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
}
trap cleanup EXIT

printf '{\n  "route": "old",\n  "dry_run": true\n}\n' > "$CFG"

"$GW" -mode legacy -addr "$LEGACY" >/dev/null 2>&1 &
pids+=("$!")
"$GW" -mode new -addr "$NEW" >/dev/null 2>&1 &
pids+=("$!")
"$GW" -mode gateway -addr "$GATEWAY" -legacy "$LEGACY" -new "$NEW" -config "$CFG" >"$GWLOG" 2>&1 &
pids+=("$!")

echo "=== 旧系统原始回显（字段/枚举都是旧口径） ==="
curl -s --noproxy '*' --retry 10 --retry-connrefused --retry-delay 1 "http://$LEGACY/legacy/customer?id=c-1002"
echo
echo "=== 新系统领域回显（经 ACL 翻译） ==="
curl -sS --noproxy '*' --retry 10 --retry-connrefused --retry-delay 1 "http://$NEW/new/customer?id=c-1002"
echo
echo "=== 网关 dry-run：只记录差异，仍由旧系统服务 ==="
curl -sS --noproxy '*' --retry 10 --retry-connrefused --retry-delay 1 "http://$GATEWAY/customer?id=c-1002"
echo
printf '{\n  "route": "new",\n  "dry_run": false\n}\n' > "$CFG"
echo "=== 改配置切到新实现（不重启进程） ==="
curl -sS --noproxy '*' "http://$GATEWAY/customer?id=c-1002"
echo
printf '{\n  "route": "old",\n  "dry_run": false\n}\n' > "$CFG"
echo "=== 一键回切到旧实现 ==="
curl -sS --noproxy '*' "http://$GATEWAY/customer?id=c-1002"
echo
echo "=== 网关双跑日志 ==="
cat "$GWLOG"
echo "=== 失败路径 1：旧系统不可用 ==="
kill "${pids[0]}" 2>/dev/null || true
wait "${pids[0]}" 2>/dev/null || true
curl -sS --noproxy '*' -o /dev/null -w 'http_code=%{http_code}\n' "http://$GATEWAY/customer?id=c-1002"
curl -sS --noproxy '*' "http://$GATEWAY/customer?id=c-1002"
echo
echo "=== 失败路径 2：路由配置非法 ==="
"$GW" -mode check -config production/route-bad.json
echo "check exit=$?"
echo "=== 边界可检查：领域层旧字段扫描 ==="
"$GW" -mode lint -dir fixtures/domain-before
echo "lint-before exit=$?"
"$GW" -mode lint -dir fixtures/domain-after
echo "lint-after exit=$?"

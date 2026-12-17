#!/usr/bin/env bash
# 59.2 可退验证：备份 rules.yml → 把告警阈值从 6 天改成 10 天 → 规则单测 FAIL → 恢复 → PASS。
set -uo pipefail
cd "$(dirname "$0")"
IMAGE="${IMAGE:-prom/prometheus:v2.55.1}"
BAK="rules.yml.bak.$$"
cp rules.yml "$BAK"
restore() { mv -f "$BAK" rules.yml 2>/dev/null || true; }
trap restore EXIT

test_rules() {
  docker run --rm --entrypoint promtool -v "$PWD":/w -w /w "$IMAGE" test rules rules_test.yml
}

echo "== 1. 备份 rules.yml -> $BAK =="
if command -v sha1sum >/dev/null 2>&1; then sha1sum "$BAK"; else shasum "$BAK"; fi

echo "== 2. 改坏：告警阈值 6 天 -> 10 天（想悄悄消警）=="
python3 - <<'PY'
p = 'rules.yml'
s = open(p, encoding='utf-8').read()
assert '6 * 86400' in s
open(p, 'w', encoding='utf-8').write(s.replace('6 * 86400', '10 * 86400'))
PY
grep -n '10 \* 86400' rules.yml

echo "== 3. 跑规则单测（预期 FAIL）=="
test_rules
RC_FAIL=$?
echo "promtool test rules 退出码 = $RC_FAIL"
if [ "$RC_FAIL" -eq 0 ]; then echo "错误：改坏后本应失败"; restore; exit 1; fi

echo "== 4. 恢复 .bak =="
restore
grep -n '6 \* 86400' rules.yml

echo "== 5. 再跑规则单测（预期 PASS）=="
test_rules
RC_PASS=$?
echo "promtool test rules 退出码 = $RC_PASS"
if [ "$RC_PASS" -ne 0 ]; then echo "错误：恢复后应通过"; exit 1; fi
echo "== 可退闭环：FAIL($RC_FAIL) -> 恢复 -> PASS($RC_PASS) =="

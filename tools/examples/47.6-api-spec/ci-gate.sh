#!/usr/bin/env bash
# 可抄版兼容性闸门。放进仓库 ci/gate.sh，CI 里执行 ./ci/gate.sh。
# 环境变量：BASE / REV / DAYS / IGNORE / TODAY（TODAY 只给测试用）
set -uo pipefail

BASE=${BASE:-specs/order-v1.1.yaml}
REV=${REV:-specs/order-v2.0.yaml}
DAYS=${DAYS:-180}
IGNORE=${IGNORE:-ignore-err.txt}
TODAY=${TODAY:-$(date +%Y-%m-%d)}

fail=0
note() { printf '%s\n' "$*"; }

command -v oasdiff >/dev/null 2>&1 || { note "FATAL: 没装 oasdiff（go install github.com/oasdiff/oasdiff@v1.43.0）"; exit 2; }

note "== 闸门 1/3：破坏性变更 =="
note "   base=$BASE"
note "   rev =$REV"
note "   days=${DAYS}（弃用期下限，天）"
out=$(oasdiff breaking "$BASE" "$REV" --fail-on ERR \
        --deprecation-days-stable "$DAYS" \
        --err-ignore "$IGNORE" --color never 2>&1)
rc=$?
printf '%s\n' "$out" | sed 's/^/   /'
if [ $rc -eq 0 ]; then note "   -> PASS"; else note "   -> BLOCK"; fail=1; fi

note ""
note "== 闸门 2/3：豁免清单过期检查 =="
if [ -f "$IGNORE" ]; then
  verdicts=$(grep -o '到期 [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' "$IGNORE" 2>/dev/null \
             | awk -v t="$TODAY" '{printf "%s %s\n", ($2 < t ? "过期" : "有效"), $2}')
  if [ -n "$verdicts" ]; then printf '%s\n' "$verdicts" | sed 's/^/   /'; fi
  if printf '%s\n' "$verdicts" | grep -q '^过期'; then
    note "   今天=${TODAY}，过期条目必须先重新评审"
    note "   -> BLOCK"
    fail=1
  else
    note "   今天=${TODAY}，无过期条目"
    note "   -> PASS"
  fi
else
  note "   没有豁免清单 -> PASS"
fi

note ""
note "== 闸门 3/3：豁免生效后还剩几条 error =="
n=$(printf '%s\n' "$out" | grep -c '^error')
if [ "$n" -gt 0 ]; then note "   剩 $n 条 -> BLOCK"; fail=1; else note "   剩 0 条 -> PASS"; fi

note ""
if [ $fail -eq 0 ]; then note "GATE: PASS"; exit 0; fi
note "GATE: BLOCK"
exit 1

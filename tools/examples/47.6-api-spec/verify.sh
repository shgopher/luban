#!/usr/bin/env bash
# 复跑 47.6 的全部数字与判定。正文引用的输出就是本脚本的 stdout（REPORT-prod.txt）。
# 依赖：Go 1.24+、oasdiff 1.43.0、bash。
set -uo pipefail
cd "$(dirname "$0")"
export PATH="$HOME/go/bin:$PATH"

hr() { printf '\n===== %s =====\n' "$*"; }

hr "版本"
go version
oasdiff --version
printf 'today=%s\n' "$(date +%Y-%m-%d)"

hr "原理版：字段判定器"
(cd principle && go run .)

hr "生产版 A：v1.0 → v1.1（只加可选字段/参数/端点）"
oasdiff breaking specs/order-v1.0.yaml specs/order-v1.1.yaml --color never
printf 'exit=%d\n' $?

hr "生产版 B：v1.0 → v2.0（破坏性变更清单）"
oasdiff breaking specs/order-v1.0.yaml specs/order-v2.0.yaml --color never
printf 'exit(不加 --fail-on)=%d\n' $?
oasdiff breaking specs/order-v1.0.yaml specs/order-v2.0.yaml --fail-on ERR --color never >/dev/null 2>&1
printf 'exit(--fail-on ERR)=%d\n' $?

hr "生产版 C：内容已是 v2，info.version 还写 1.1.0"
oasdiff breaking specs/order-v1.1.yaml specs/order-v2.1-undeclared.yaml --fail-on MISSING-VERSION-BUMP --color never 2>&1 \
  | grep -E '^(error|warning|versioning|[0-9]+ changes)'
printf 'exit(--fail-on MISSING-VERSION-BUMP)=%d\n' "${PIPESTATUS[0]}"

hr "生产版 D0：只标 deprecated，不给 x-sunset"
oasdiff breaking specs/order-v1.1.yaml specs/order-v1.2-nosunset.yaml --deprecation-days-stable 180 --fail-on ERR --color never
printf 'exit=%d\n' $?

hr "生产版 D：只加弃用标记（deprecated + x-sunset 2027-06-30），弃用期下限 180 天"
oasdiff breaking specs/order-v1.1.yaml specs/order-v1.2-deprecate.yaml --deprecation-days-stable 180 --color never
printf 'exit=%d\n' $?

hr "生产版 E：同样弃用，但 x-sunset 只剩 25 天"
oasdiff breaking specs/order-v1.1.yaml specs/order-v1.2-too-soon.yaml --deprecation-days-stable 180 --fail-on ERR --color never
printf 'exit=%d\n' $?

hr "生产版 F：已弃用，但在 sunset 之前就删端点"
oasdiff breaking specs/order-v1.2-deprecate.yaml specs/order-v2.0.yaml --deprecation-days-stable 180 --fail-on ERR --color never
printf 'exit=%d\n' $?

hr "生产版 G：同上 + 豁免清单（ignore-err-v2.txt）"
oasdiff breaking specs/order-v1.2-deprecate.yaml specs/order-v2.0.yaml --deprecation-days-stable 180 \
  --err-ignore ignore-err-v2.txt --color never
printf 'exit=%d\n' $?

hr "闸门场景 1：兼容发版 v1.1 → v1.2"
BASE=specs/order-v1.1.yaml REV=specs/order-v1.2-deprecate.yaml ./ci-gate.sh 2>&1 \
  | grep -E '闸门|-> (PASS|BLOCK)|有效|剩|GATE|No breaking'
printf 'gate_exit=%d\n' "${PIPESTATUS[0]}"

hr "闸门场景 2：破坏性变更没升版本 v1.1 → v2.1-undeclared"
BASE=specs/order-v1.1.yaml REV=specs/order-v2.1-undeclared.yaml ./ci-gate.sh 2>&1 \
  | grep -E '闸门|changes:|-> (PASS|BLOCK)|剩|GATE' 
printf 'gate_exit=%d\n' "${PIPESTATUS[0]}"

hr "闸门场景 3：大版本白名单放行 v1.2 → v2.0"
BASE=specs/order-v1.2-deprecate.yaml REV=specs/order-v2.0.yaml IGNORE=ignore-err-v2.txt ./ci-gate.sh 2>&1 \
  | grep -E '闸门|changes:|-> (PASS|BLOCK)|有效|剩|GATE' 
printf 'gate_exit=%d\n' "${PIPESTATUS[0]}"

hr "闸门场景 4：白名单里有过期条目"
sed 's/到期 2027-06-30/到期 2026-01-01/' ignore-err-v2.txt > .cache-ignore-expired.txt
BASE=specs/order-v1.2-deprecate.yaml REV=specs/order-v2.0.yaml IGNORE=.cache-ignore-expired.txt ./ci-gate.sh 2>&1 \
  | grep -E '闸门|-> (PASS|BLOCK)|过期|今天|GATE' 
printf 'gate_exit=%d\n' "${PIPESTATUS[0]}"
rm -f .cache-ignore-expired.txt

hr "发布公告素材：changelog --format markdown"
oasdiff changelog specs/order-v1.1.yaml specs/order-v2.0.yaml --format markdown

hr "运行时对拍：同一份旧客户端打 /v1 与 /v2"
(cd replay && go run .)

hr "完成"

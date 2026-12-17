#!/usr/bin/env bash
# 在 production/ 目录下运行：用 openpolicyagent/opa:1.23.3 解释 gate.rego，跑两份输入。
set -u

opa() {
  docker run --rm -v "$PWD":/work -w /work openpolicyagent/opa:1.23.3 "$@"
}

echo "== opa version =="
opa version

echo
echo "== selection-good.json：消息队列选型（九道门证据齐全）=="
opa eval -d gate.rego -i selection-good.json -f raw 'data.selection.report'

echo
echo "== selection-bad.json：缓存中间件选型（3 道门没过，法务有未过期豁免）=="
opa eval -d gate.rego -i selection-bad.json -f raw 'data.selection.report'

echo
echo "== 机器判断：CI 只看 data.selection.allow =="
printf 'good allow='
opa eval -d gate.rego -i selection-good.json -f raw 'data.selection.allow'
printf 'bad  allow='
opa eval -d gate.rego -i selection-bad.json -f raw 'data.selection.allow'

echo
echo "== 策略单元测试 =="
opa test gate.rego gate_test.rego -v
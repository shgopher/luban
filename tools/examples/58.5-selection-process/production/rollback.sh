#!/usr/bin/env bash
# 可退一：策略被改坏，单元测试拦下 → 从备份回滚 → 测试恢复通过。
set -u

opa() {
  docker run --rm -v "$PWD":/work -w /work openpolicyagent/opa:1.23.3 "$@"
}

cp gate.rego gate.rego.bak

echo "== 改坏策略：把候选长名单的门槛从 >= 3 放宽成 >= 1 =="
sed -i 's/object.get(input, "candidates", 0) >= 3/object.get(input, "candidates", 0) >= 1/' gate.rego
grep -n 'candidates", 0) >=' gate.rego

echo
echo "== 改坏后跑测试（期望：FAIL，改坏的策略过不了测试）=="
opa test gate.rego gate_test.rego || echo "测试失败，退出码=$?"

echo
echo "== 从 gate.rego.bak 回滚 =="
cp gate.rego.bak gate.rego
grep -n 'candidates", 0) >=' gate.rego

echo
echo "== 回滚后跑测试（期望：PASS）=="
opa test gate.rego gate_test.rego

rm -f gate.rego.bak
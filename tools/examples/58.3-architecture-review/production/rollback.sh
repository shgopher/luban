#!/usr/bin/env bash
# 可退：① 把策略从 deny 降成 warn（不阻断，只看告警）；② 策略改坏后从备份恢复。
set -uo pipefail
IMG=openpolicyagent/conftest:v0.55.0

run() {
  docker run --rm -v "$PWD":/workspace -w /workspace "$IMG" test --namespace review "$@"
  echo "exit=$?"
}

echo "== 降级 1：policy-warn 只告警，不带 --fail-on-warn =="
run --policy policy-warn weak.yaml
echo "== 降级 2：policy-warn 加 --fail-on-warn，告警也能拦住 =="
run --policy policy-warn --fail-on-warn weak.yaml

echo "== 恢复：把 policy 改坏（回滚检查写反）再备份还原 =="
cp policy/review.rego /tmp/review.rego.bak
sed -i 's/not input.rollback/input.rollback/' policy/review.rego
sed -i 's/msg := "回滚方案：没有回滚或降级路径"/msg := "回滚方案：写反了，good 也会挂"/' policy/review.rego
echo "-- 改坏后跑 good.yaml --"
run --policy policy good.yaml
cp /tmp/review.rego.bak policy/review.rego
echo "-- 从备份恢复后跑 good.yaml --"
run --policy policy good.yaml
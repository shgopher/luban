#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

IMAGE=prom/prometheus:v2.54.1

echo "== 失败路径 1：changes_per_deploy 整套消失，缺失告警必须响 =="
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" test rules failure_missing_pair.yml

echo
echo "== 失败路径 2：把 -10% 阈值放松成 -90%，配对告警应被回归测试拦住 =="
cp rules.yml .rules.work.yml
sed 's/< -0.10/< -0.90/' .rules.work.yml > rules.tmp.yml
mv rules.tmp.yml rules.yml
set +e
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" test rules rules_test.yml
rc=$?
set -e
mv .rules.work.yml rules.yml
echo "promtool 退出码=$rc（非 0 表示回归被拦住；规则已恢复）"
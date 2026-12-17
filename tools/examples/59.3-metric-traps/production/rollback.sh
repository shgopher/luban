#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

IMAGE=prom/prometheus:v2.54.1
cp rules.yml rules.yml.bak

echo "== 演练：先把规则改坏（阈值从 -10% 放松到 -90%）=="
sed 's/< -0.10/< -0.90/' rules.yml.bak > rules.yml
set +e
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" test rules rules_test.yml
rc=$?
set -e
echo "改坏后的 promtool 退出码=$rc"

echo
echo "== 回滚：从 rules.yml.bak 恢复，再跑一次 =="
mv rules.yml.bak rules.yml
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" test rules rules_test.yml
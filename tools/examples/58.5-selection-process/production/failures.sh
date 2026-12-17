#!/usr/bin/env bash
# 两条真实失败路径：缺字段、豁免过期。都在远程 Docker 里实跑。
set -u

opa() {
  docker run --rm -v "$PWD":/work -w /work openpolicyagent/opa:1.23.3 "$@"
}

echo "== 失败路径一：budget 字段漏填（不是放行，而是按未通过处理）=="
opa eval -d gate.rego -i selection-missing.json -f raw 'data.selection.report'

echo
echo "== 失败路径二：豁免 2026-12-01 已过期（评估日 2026-12-17），重新 BLOCK =="
opa eval -d gate.rego -i selection-expired.json -f raw 'data.selection.report'
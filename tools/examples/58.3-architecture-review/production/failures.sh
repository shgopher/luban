#!/usr/bin/env bash
# 三条真实失败路径：材料缺项、YAML 写坏、忘加 namespace 导致 0 条规则静默放行。
set -uo pipefail
IMG=openpolicyagent/conftest:v0.55.0

run_with_ns() {
  docker run --rm -v "$PWD":/workspace -w /workspace "$IMG" test --namespace review --policy "$1" "$2"
  echo "exit=$?"
}

run_no_ns() {
  docker run --rm -v "$PWD":/workspace -w /workspace "$IMG" test --policy "$1" "$2"
  echo "exit=$?"
}

echo "== 失败路径 1：weak.yaml 缺 NFR 数字 / 备选 / 回滚 =="
run_with_ns policy weak.yaml
echo "== 失败路径 2：broken.yaml 缩进写坏，YAML 解析报错 =="
run_with_ns policy broken.yaml
echo "== 失败路径 3：忘加 --namespace review，0 条规则静默放行 =="
run_no_ns policy weak.yaml
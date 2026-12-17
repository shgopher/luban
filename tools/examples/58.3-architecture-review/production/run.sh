#!/usr/bin/env bash
# 一条命令跑完生产版门禁：good.yaml 全部通过，weak.yaml 被拦下。
set -uo pipefail
IMG=openpolicyagent/conftest:v0.55.0

run() {
  docker run --rm -v "$PWD":/workspace -w /workspace "$IMG" test --namespace review --policy "$1" "$2"
  echo "exit=$?"
}

echo "== good.yaml（材料齐） =="
run policy good.yaml
echo "== weak.yaml（材料不齐） =="
run policy weak.yaml
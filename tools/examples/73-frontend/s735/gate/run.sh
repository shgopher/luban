#!/usr/bin/env bash
# 73.5 增补节 前端测试与质量门禁：单元测试 + 体积预算 + 禁用模式三层门禁
set -uo pipefail
cd "$(dirname "$0")"
mkdir -p raw
{ echo "node $(node -v)"; echo "os $(uname -srm)"; } > raw/00-env.txt
node tools/gate.mjs > raw/01-gate.txt 2>&1; rc=$?
echo "gate exit=$rc" >> raw/01-gate.txt
cat raw/01-gate.txt
node --test tests/app.test.mjs > raw/02-app-only.txt 2>&1 || true

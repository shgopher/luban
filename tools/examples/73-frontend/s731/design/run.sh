#!/usr/bin/env bash
# 73.1 增补节 设计系统与组件库治理：tokens 生成 + 对比度体检 + 组件漂移检查
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p raw
{ echo "node $(node -v)"; echo "os $(uname -srm)"; } > raw/00-env.txt
node tools/tokens.mjs | tee raw/01-tokens.txt

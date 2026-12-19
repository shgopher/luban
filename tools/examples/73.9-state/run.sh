#!/usr/bin/env bash
# 73.9 前端状态管理与数据流：原理版 + 生产版一键复跑（只需 Node，无 npm install 以外的依赖）
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p raw
if [ ! -d node_modules/@tanstack/query-core ]; then npm i --no-audit --no-fund; fi
{
  echo "node $(node -v)"
  echo "os $(uname -srm)"
  echo "tanstack-query-core $(node -e "console.log(JSON.parse(require('fs').readFileSync('node_modules/@tanstack/query-core/package.json','utf8')).version)")"
  node -e "console.log('sqlite-free: in-memory http server on 127.0.0.1:0')"
} > raw/00-env.txt
node principle/state.mjs | tee raw/01-principle.txt
node prod/client.mjs | tee raw/02-prod.txt

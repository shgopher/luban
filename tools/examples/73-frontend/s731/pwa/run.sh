#!/usr/bin/env bash
# 73.1 增补节 PWA / Service Worker 实测：优先用环境变量 T73_CHROME 指定的 Chrome，否则用 macOS 默认安装路径
set -euo pipefail
cd "$(dirname "$0")"
export T73_CHROME="${T73_CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
mkdir -p raw
{
  echo "node $(node -v)"
  echo "os $(uname -srm)"
  echo "chrome $("$T73_CHROME" --version 2>/dev/null | head -1)"
} > raw/00-env.txt
node tests/pwa-test.js | tee raw/01-pwa.txt

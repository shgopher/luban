#!/usr/bin/env bash
# 73.10 桌面端架构：原理版更新状态机 + 真 Electron 45.8.2 应用一键复跑
set -euo pipefail
cd "$(dirname "$0")"
if [ ! -d node_modules/electron/dist ]; then
  npm i --no-audit --no-fund
  [ -d node_modules/electron/dist ] || node node_modules/electron/install.js
fi
mkdir -p raw
{
  echo "node $(node -v)"
  echo "os $(uname -srm)"
  echo "electron $(node -e "console.log(JSON.parse(require('fs').readFileSync('node_modules/electron/package.json','utf8')).version)")"
  echo "Electron.app 运行时体积 $(du -sh node_modules/electron/dist/Electron.app | awk '{print $1}')"
  if [ -d prod/dist/mac-arm64 ]; then
    APP=$(ls -d prod/dist/mac-arm64/*.app)
    echo "打包后 .app 体积 $(du -sh "$APP" | awk '{print $1}')"
    echo "app.asar $(du -sh "$APP/Contents/Resources/app.asar" | awk '{print $1}')"
  fi
} > raw/00-env.txt
node principle/updater.mjs | tee raw/01-principle.txt
./node_modules/.bin/electron prod/app 2>&1 | tee raw/02-electron.txt

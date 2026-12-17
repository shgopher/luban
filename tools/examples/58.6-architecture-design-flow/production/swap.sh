#!/usr/bin/env bash
# 用法：./swap.sh app-weighted.conf；先 nginx -t，语法不过就自动退回上一份
set -euo pipefail
cd "$(dirname "$0")"
cp active/app.conf active/app.conf.bak
cp "conf/$1" active/app.conf
if ! docker exec luban586-nginx nginx -t >/tmp/luban586-nginx-t.log 2>&1; then
  mv active/app.conf.bak active/app.conf
  echo "nginx -t 失败，已恢复上一份配置："
  cat /tmp/luban586-nginx-t.log
  exit 1
fi
docker exec luban586-nginx nginx -s reload
sleep 0.5
echo "已切换到 $1"

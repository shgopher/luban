#!/usr/bin/env bash
# 回退到 swap 之前的配置（若没有备份则回到基线 app.conf）并重载
set -euo pipefail
cd "$(dirname "$0")"
if [ -f active/app.conf.bak ]; then
  mv active/app.conf.bak active/app.conf
else
  cp conf/app.conf active/app.conf
fi
docker exec luban586-nginx nginx -t
docker exec luban586-nginx nginx -s reload
sleep 0.5
echo "已回退到上一份配置"

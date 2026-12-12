#!/usr/bin/env bash
# 退场：删容器、删卷，确认端口释放。
set -uo pipefail
cd "$(dirname "$0")"
CONT=pgv640
VOL=pgv640data
PORT=55432

docker rm -f "$CONT" 2>/dev/null && echo "容器 $CONT 已删"
docker volume rm "$VOL" 2>/dev/null && echo "卷 $VOL 已删"
if ss -lnt 2>/dev/null | grep -q ":${PORT} "; then
  echo "端口 ${PORT} 仍被占用："; ss -lntp | grep ":${PORT} "
else
  echo "端口 ${PORT} 已释放"
fi

#!/usr/bin/env bash
# 退：停容器、删数据卷、确认端口释放。
set -u
NAME=mqtt690
VOL=mqtt690-data

echo "\$ docker stop $NAME && docker rm $NAME"
docker stop "$NAME" >/dev/null && docker rm "$NAME" >/dev/null
echo "\$ docker volume rm $VOL"
docker volume rm "$VOL" >/dev/null 2>&1 || echo "卷 $VOL 不存在或仍被占用"
echo
echo "\$ ss -lntp | grep -E '1883|18083' || echo '1883/18083 已释放'"
ss -lntp | grep -E '1883|18083' || echo '1883/18083 已释放'

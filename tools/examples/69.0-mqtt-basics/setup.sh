#!/usr/bin/env bash
# 起一台单节点 EMQX，端口只绑回环；数据挂命名卷，重启后保留消息还在。
set -u
NAME=mqtt690
VOL=mqtt690-data
IMAGE=emqx/emqx:5.8.4

if docker ps -a --format '{{.Names}}' | grep -qx "$NAME"; then
  echo "容器 $NAME 已存在，先 teardown.sh 再跑本脚本"
  exit 1
fi

echo "\$ docker run -d --name $NAME -p 127.0.0.1:1883:1883 -p 127.0.0.1:18083:18083 -e EMQX_NODE__NAME=emqx@127.0.0.1 -v $VOL:/opt/emqx/data $IMAGE"
docker run -d --name "$NAME" \
  -p 127.0.0.1:1883:1883 \
  -p 127.0.0.1:18083:18083 \
  -e EMQX_NODE__NAME=emqx@127.0.0.1 \
  -v "$VOL":/opt/emqx/data \
  "$IMAGE"

echo
echo "\$ docker ps --filter name=$NAME --format '{{.Names}} {{.Status}} {{.Ports}}'"
for _ in $(seq 1 60); do
  if docker exec "$NAME" emqx_ctl status >/dev/null 2>&1; then break; fi
  sleep 1
done
docker ps --filter "name=$NAME" --format '{{.Names}} {{.Status}} {{.Ports}}'
echo
echo "\$ docker exec $NAME emqx_ctl status"
docker exec "$NAME" emqx_ctl status

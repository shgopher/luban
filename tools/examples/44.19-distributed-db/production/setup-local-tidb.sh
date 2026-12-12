#!/bin/sh
# 本机 TiDB v8.5.2 单进程 unistore 模式（不依赖 PD/TiKV，适合 4GiB Docker VM）。
# 先确认镜像可用：docker pull docker.m.daocloud.io/pingcap/tidb:v8.5.2
set -e

docker run -d --name luban4419-tidb9 --memory 600m -p 14004:4000 \
  docker.m.daocloud.io/pingcap/tidb:v8.5.2 \
  -store unistore -path /tmp/tidb4419 -host 0.0.0.0 -status 10080

# 验证：go run . -mode tidb -dsn 'root@tcp(127.0.0.1:14004)/test'
# 本脚本不删除任何已有对象；重跑请换容器名或先自行确认旧容器状态。

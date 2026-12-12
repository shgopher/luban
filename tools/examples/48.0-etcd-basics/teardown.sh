#!/bin/bash
# 48.0-etcd-basics 退场：停并删容器、确认端口释放
set -u
R="$(cd "$(dirname "$0")" && pwd)/raw.txt"
step(){ echo "" >>"$R"; echo "\$ $*" >>"$R"; }

step 'docker stop etcd0'
docker stop etcd0 >>"$R" 2>&1
step 'docker rm etcd0'
docker rm etcd0 >>"$R" 2>&1
step 'ss -ltn | grep 2379 || echo "2379 已释放"'
(ss -ltn | grep 2379 || echo "2379 已释放") >>"$R" 2>&1
echo "退场完成"

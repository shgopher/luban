#!/usr/bin/env bash
# 容器内：1 个 nameserver + 3 个 broker 组成一个 DLedger（Raft）组
set -x
mkdir -p /store
sh mqnamesrv > /tmp/ns.log 2>&1 &
sleep 8
for n in 0 1 2; do
  sh mqbroker -c /conf/n$n.conf > /tmp/b$n.log 2>&1 &
  sleep 3
done
wait

#!/bin/bash
# 配置自检：起一个按 redis.conf 跑的实例，逐项确认保护是不是真开着，再演练一次热退
set -euo pipefail
R=/tmp/redis-prod-conf
rm -rf "$R"; mkdir -p "$R"
redis-server ./redis.conf --port 6430 --daemonize yes
sleep 0.8

echo "-- 持久化三问 --"
redis-cli -p 6430 config get appendfsync | tr '\n' ' '; echo
redis-cli -p 6430 info persistence | grep -E "aof_enabled|aof_last_write_status|aof_last_bgrewrite_status" | tr -d '\r'

echo "-- 复制缓冲 --"
redis-cli -p 6430 config get repl-backlog-size | tr '\n' ' '; echo
redis-cli -p 6430 info replication | grep -E "^role|connected_slaves" | tr -d '\r'

echo "-- 拒写保护（这一份默认没开）--"
redis-cli -p 6430 config get min-replicas-to-write | tr '\n' ' '; echo

echo "-- 真写一条 --"
redis-cli -p 6430 set order:42 paid
redis-cli -p 6430 ttl order:42

echo "-- 热退：关 AOF 追加，文件保留 --"
redis-cli -p 6430 config set appendonly no
redis-cli -p 6430 info persistence | grep aof_enabled | tr -d '\r'
redis-cli -p 6430 set order:43 paid

redis-cli -p 6430 shutdown nosave
echo "-- 结束 --"

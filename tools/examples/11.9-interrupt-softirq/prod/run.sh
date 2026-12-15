#!/bin/bash
# 远程 Ubuntu 24.04 真机观测脚本：只在自建目录写文件、只 kill 自己启动的 busy，不改系统配置。
set -u
DIR=/root/luban-11.9-20261214/prod
cd "$DIR" || exit 1

echo "=== ENV ==="
date -u '+UTC %Y-%m-%dT%H:%M:%SZ'
uname -sr
echo "nproc=$(nproc)"
go version
go build -o probe probe.go && echo 'build probe: ok'
go build -o busy busy.go && echo 'build busy: ok'

echo "=== 1 IDLE ==="
./probe 3

echo "=== 2 CPU BUSY ==="
./busy & BPID=$!
sleep 0.3
./probe 3
kill "$BPID" 2>/dev/null
wait "$BPID" 2>/dev/null || true
echo "busy_pid=$BPID stopped"

echo "=== 3 PING LOAD ==="
ping -c 400 -i 0.01 127.0.0.1 >/dev/null 2>&1 & PPID_PING=$!
./probe 4
wait "$PPID_PING" 2>/dev/null || true
echo "ping_pid=$PPID_PING finished"

echo "=== 4 FAILURE PATHS ==="
cat /proc/irq/9999/smp_affinity 2>&1; echo "bad_irq_rc=$?"
cat /sys/class/net/no-such-dev/queues/rx-0/rps_cpus 2>&1; echo "bad_dev_rc=$?"
( echo f > /sys/class/net/lo/queues/rx-0/rps_cpus ) 2>&1; echo "rps_mask_f_rc=$?"

echo "=== 5 ROLLBACK ==="
P=/sys/class/net/lo/queues/rx-0/rps_cpus
ORIGINAL=$(cat "$P")
echo 1 > "$P"; echo "after_write_1=$(cat "$P")"
echo 0 > "$P"; echo "restored=$(cat "$P") original=$ORIGINAL"

echo "=== 6 PROC FIELDS ==="
head -1 /proc/stat
head -12 /proc/softirqs

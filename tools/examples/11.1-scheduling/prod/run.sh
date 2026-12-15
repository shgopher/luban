#!/usr/bin/env bash
# 在远程 Ubuntu 上跑一次「4 个可运行线程 / 0.1 核配额」的调度节流实验。
# 只创建并修改自己命名的 cgroup 子组，不删除任何既有内容。
set -u

CG=/sys/fs/cgroup/luban111-probe2
WORK=/root/luban-11.1-20261214

echo "== ENV =="
uname -sr
. /etc/os-release
echo "PRETTY_NAME=$PRETTY_NAME"
go version
pidstat -V | head -1
echo "cgroup_fs=$(stat -fc %T /sys/fs/cgroup)"
echo "nproc=$(nproc)"

echo "== SETUP =="
mkdir -p "$CG"
printf '10000 100000\n' > "$CG/cpu.max"
echo "cpu.max=$(cat "$CG/cpu.max")"
echo "== cpu.stat before =="
cat "$CG/cpu.stat"

cd "$WORK/prod" || exit 3
./spin 4 > "$WORK/prod/spin.out" 2>&1 &
pid=$!
echo "$pid" > "$CG/cgroup.procs"
sleep 1

echo "== SPIN =="
cat "$WORK/prod/spin.out"
echo "threads=$(ls /proc/$pid/task | wc -l | tr -d ' ')"

echo "== cpu.stat after =="
cat "$CG/cpu.stat"

echo "== pidstat -w -p $pid 1 2 =="
pidstat -w -p "$pid" 1 2
wait "$pid"

echo "== FAIL 1: old CFS knob =="
cat /proc/sys/kernel/sched_min_granularity_ns 2>&1
echo "exit=$?"

echo "== FAIL 2: taskset to CPU 3 on a 1-CPU machine =="
taskset -cp 3 0 2>&1
echo "exit=$?"

echo "== ROLLBACK =="
printf 'max 100000\n' > "$CG/cpu.max"
echo "cpu.max=$(cat "$CG/cpu.max")"

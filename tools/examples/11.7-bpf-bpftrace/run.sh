#!/bin/bash
# 在 Ubuntu 24.04 / root 下复跑 11.7 的全部步骤。
# 失败路径里预期会报错的命令用 || true 兜住，不让脚本提前退出。
set -euo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"
LAB=/root/ebpf-lab
mkdir -p "$LAB"
cp "$DIR"/{execve.h,execve.bpf.c,execve.c,execve.bt,trigger.sh,bad.bpf.c,main.go} "$LAB"/
cd "$LAB"

echo "===== 0. 环境 ====="
grep PRETTY /etc/os-release
uname -sr
test -r /sys/kernel/btf/vmlinux && echo "BTF: /sys/kernel/btf/vmlinux 存在 ($(stat -c %s /sys/kernel/btf/vmlinux) bytes)"

echo "===== 1. 装 ====="
export DEBIAN_FRONTEND=noninteractive
apt-get install -y clang llvm libbpf-dev make golang-go
clang --version | head -1
bpftool version
bpftrace --version
go version

echo "===== 2. 起：bpftrace 最短闭环 ====="
# timeout 负责收尾，退出码 124 是预期值
timeout 8 bpftrace "$LAB/execve.bt" > "$LAB/bt.txt" 2>&1 &
BTPID=$!
sleep 1
"$LAB/trigger.sh" >/dev/null
wait "$BTPID" || true
cat "$LAB/bt.txt"

echo "===== 2b. 起：libbpf + CO-RE ====="
bpftool btf dump file /sys/kernel/btf/vmlinux format c > vmlinux.h
clang -g -O2 -target bpf -D__TARGET_ARCH_x86_64 -I. -c execve.bpf.c -o execve.bpf.o
bpftool gen skeleton execve.bpf.o > execve.skel.h
gcc -O2 -g -Wall -I. execve.c -lbpf -lelf -lz -o execve
./execve > run.txt 2>&1 &
EPID=$!
sleep 1
/bin/ls /tmp >/dev/null
/bin/echo marker
/usr/bin/id >/dev/null
wait "$EPID"
cat run.txt

echo "===== 3. 连：Go 侧 ====="
mkdir -p go
cp main.go execve.bpf.o go/
cd go
export GOPROXY=https://goproxy.cn,direct
go mod init ebpf-lab 2>/dev/null || true
go get github.com/cilium/ebpf@v0.16.0
go build -o execve-go .
./execve-go > gorun.txt 2>&1 &
GPID=$!
sleep 1
/bin/ls /tmp >/dev/null
/bin/echo go-marker
/usr/bin/whoami >/dev/null
wait "$GPID"
cat gorun.txt
cd "$LAB"

echo "===== 4. 验 ====="
bpftool feature probe 2>/dev/null | grep program_type | head -6
./execve >/dev/null 2>&1 &
sleep 1
bpftool prog list | grep handle_execve || true
wait || true

echo "===== 5. 退 ====="
echo "BEFORE=$(bpftool prog list | grep -c handle_execve)"
./execve >/dev/null 2>&1 &
sleep 1
echo "DURING=$(bpftool prog list | grep -c handle_execve)"
wait || true
echo "AFTER=$(bpftool prog list | grep -c handle_execve)"
echo "PINS=$(ls -A /sys/fs/bpf | wc -l)"

echo "===== 6a. 失败：权限（非 root 边界，不是本示例的日常状态）====="
setpriv --reuid=65534 --regid=65534 --clear-groups \
  bpftool map create /sys/fs/bpf/luban_noperm type hash key 4 value 4 entries 1 name luban_noperm || true

echo "===== 6b. 失败：map 满 ====="
bpftool map create /sys/fs/bpf/luban_tiny type hash key 4 value 4 entries 1 name luban_tiny
bpftool map update pinned /sys/fs/bpf/luban_tiny key 1 0 0 0 value 1 0 0 0
bpftool map update pinned /sys/fs/bpf/luban_tiny key 2 0 0 0 value 2 0 0 0 || true
bpftool map dump pinned /sys/fs/bpf/luban_tiny
rm -f /sys/fs/bpf/luban_tiny

echo "===== 6c. 失败：verifier 拒绝 ====="
clang -g -O2 -target bpf -D__TARGET_ARCH_x86_64 -I. -c bad.bpf.c -o bad.bpf.o
bpftool prog load bad.bpf.o /sys/fs/bpf/luban_bad type tracepoint 2>&1 | grep -E 'infinite loop detected|failed to load' || true
rm -f /sys/fs/bpf/luban_bad

echo "===== 完成 ====="

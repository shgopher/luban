#!/bin/sh
# 远程生产版采集：只在本脚本自建目录里写文件，只停止/删除本脚本自建的同名容器。
set -u
cd /root/luban-virt-20261214 || exit 1

echo '=== A. 环境与虚拟化判定 ==='
date -u '+%F %T UTC'
uname -r
. /etc/os-release
echo "$PRETTY_NAME"
nproc
systemd-detect-virt
lscpu | grep -E 'Model name|CPU\(s\)|Virtualization|Hypervisor vendor'
grep -m1 -o -E 'vmx|svm' /proc/cpuinfo
cat /sys/hypervisor/type 2>/dev/null || echo 'no /sys/hypervisor/type'

echo '=== B. st 与 CPU 时间去向 ==='
head -1 /proc/stat
vmstat 1 3
mpstat -P ALL 1 2 | tail -5

echo '=== C. vCPU 拓扑 ==='
lscpu -e | head -3
cat /sys/devices/system/cpu/cpu0/topology/thread_siblings_list

echo '=== D. virtio 队列与中断 ==='
grep -i virtio /proc/interrupts
echo "vda_mq_queues=$(ls /sys/block/vda/mq 2>/dev/null | wc -l)"
echo "vda_nr_requests=$(cat /sys/block/vda/queue/nr_requests)"
ip -o link | head -3
ethtool -l ens17 2>&1 | head -12

echo '=== E. KSM 与失败路径 1（错误设备名） ==='
echo "ksm_run=$(cat /sys/kernel/mm/ksm/run)"
cat /sys/block/sda/mq 2>&1 | head -2

echo '=== F. 失败路径 2（没有 libvirt） ==='
virsh dommemstat demo 2>&1 | head -2

echo '=== G. cgroup v2 配额：0.1 核 ==='
CGO_ENABLED=0 go build -o busy busy.go
docker run -d --name luban-virt-busy --cpus 0.1 -v /root/luban-virt-20261214:/work:ro ubuntu:24.04 /work/busy >/dev/null
sleep 3
docker exec luban-virt-busy cat /sys/fs/cgroup/cpu.max
docker exec luban-virt-busy cat /sys/fs/cgroup/cpu.stat
docker stop luban-virt-busy >/dev/null
docker rm luban-virt-busy >/dev/null

echo '=== H. 对照组：1 核 ==='
docker run -d --name luban-virt-busy1 --cpus 1 -v /root/luban-virt-20261214:/work:ro ubuntu:24.04 /work/busy >/dev/null
sleep 3
docker exec luban-virt-busy1 cat /sys/fs/cgroup/cpu.max
docker exec luban-virt-busy1 cat /sys/fs/cgroup/cpu.stat
docker stop luban-virt-busy1 >/dev/null
docker rm luban-virt-busy1 >/dev/null

echo '=== I. 失败路径 3（64 MiB 限额写 200 MiB） ==='
CGO_ENABLED=0 go build -o alloc alloc.go
docker run -d --name luban-virt-oom --memory 64m -v /root/luban-virt-20261214:/work:ro ubuntu:24.04 /work/alloc
sleep 2
docker inspect luban-virt-oom -f '{{json .State}}'
docker rm -f luban-virt-oom >/dev/null

echo '=== END ==='

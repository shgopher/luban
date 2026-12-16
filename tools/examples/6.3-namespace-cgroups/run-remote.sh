#!/bin/bash
# 在远程 Ubuntu 上跑：mkdir -p /root/luban63-20261216; 上传本目录后 bash run-remote.sh
# 只操作自建目录 /root/luban63-20261216 与自建 luban63-* 容器；不删改任何既有内容。
set -u
cd /root/luban63-20261216/principle || exit 1

echo "=== ENV ==="
echo "date=$(date -u +%FT%TZ)"
uname -a
docker version --format 'docker={{.Server.Version}}'
go version
echo "cgroup_fs=$(stat -fc %T /sys/fs/cgroup/)"
echo "controllers=$(cat /sys/fs/cgroup/cgroup.controllers)"

echo "=== P1 UTS namespace ==="
go run uts/main.go
echo "outer_hostname=$(hostname)"

echo "=== P2 cgroup quota host ==="
go run quota/main.go
CGO_ENABLED=0 go build -o quota-bin quota/main.go
echo "=== P2 cgroup quota container ==="
docker run --rm --cpus=0.5 --memory=256m -v /root/luban63-20261216/principle:/work:ro alpine:3.20 /work/quota-bin

echo "=== PROD 1 proc lies ==="
docker run --rm --cpus=0.5 --memory=256m alpine:3.20 sh -c 'echo meminfo="$(head -1 /proc/meminfo)"; echo mem_max="$(cat /sys/fs/cgroup/memory.max)"; echo nproc="$(nproc)"; echo cpu_max="$(cat /sys/fs/cgroup/cpu.max)"'

echo "=== PROD 2 namespace inodes ==="
docker run --rm alpine:3.20 sh -c 'echo A_net="$(readlink /proc/self/ns/net)"; echo A_pid="$(readlink /proc/self/ns/pid)"; echo A_uts="$(readlink /proc/self/ns/uts)"; echo A_mnt="$(readlink /proc/self/ns/mnt)"'
docker run --rm alpine:3.20 sh -c 'echo B_net="$(readlink /proc/self/ns/net)"; echo B_pid="$(readlink /proc/self/ns/pid)"; echo B_uts="$(readlink /proc/self/ns/uts)"; echo B_mnt="$(readlink /proc/self/ns/mnt)"'
echo "host_net=$(readlink /proc/self/ns/net)"

echo "=== PROD 3 shared netns ==="
docker run -d --name luban63-c1 --rm alpine:3.20 sleep 300 >/dev/null
echo "c1_pid=$(docker inspect -f '{{.State.Pid}}' luban63-c1)"
echo "c1_ns_net=$(readlink /proc/$(docker inspect -f '{{.State.Pid}}' luban63-c1)/ns/net)"
docker run --rm --network container:luban63-c1 alpine:3.20 sh -c 'echo joined_ns_net="$(readlink /proc/self/ns/net)"; echo joined_ns_pid="$(readlink /proc/self/ns/pid)"'
docker run --rm --net=host alpine:3.20 sh -c 'echo host_mode_ns_net="$(readlink /proc/self/ns/net)"'
docker stop luban63-c1 >/dev/null

echo "=== PROD 4 cpu throttling ==="
docker run --rm --cpus=0.2 alpine:3.20 sh -c 'echo before; cat /sys/fs/cgroup/cpu.stat; (while :; do :; done) & p=$!; sleep 4; kill $p 2>/dev/null; echo after; cat /sys/fs/cgroup/cpu.stat'

echo "=== PROD 5 mkdir cgroup ==="
mkdir -p /sys/fs/cgroup/luban63demo
echo "default_cpu_max=$(cat /sys/fs/cgroup/luban63demo/cpu.max)"
echo '20000 100000' > /sys/fs/cgroup/luban63demo/cpu.max
echo "written_cpu_max=$(cat /sys/fs/cgroup/luban63demo/cpu.max)"
echo "procs=$(cat /sys/fs/cgroup/luban63demo/cgroup.procs)"
rmdir /sys/fs/cgroup/luban63demo

echo "=== PROD 6 oom ==="
CGO_ENABLED=0 go build -o oom-bin oom/main.go
docker run --rm --memory=32m -v /root/luban63-20261216/principle:/work:ro alpine:3.20 /work/oom-bin | tail -5
echo "oom_exit=${PIPESTATUS[0]}"
docker run -d --name luban63-oom --memory=32m -v /root/luban63-20261216/principle:/work:ro alpine:3.20 /work/oom-bin >/dev/null
sleep 3
docker inspect -f 'oomkilled={{.State.OOMKilled}} exit={{.State.ExitCode}}' luban63-oom
docker rm -f luban63-oom >/dev/null
echo "=== DONE ==="

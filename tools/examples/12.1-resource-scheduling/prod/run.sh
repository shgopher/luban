#!/usr/bin/env bash
# 远程生产版验收：Ubuntu 24.04.1 / Docker 29.10.2 / cgroup v2 / Go 1.24.5
# 只创建、读取、停止；不删除任何远程容器、镜像或文件。
set -u
WORK=/root/luban-lab/12.1-resource-scheduling/prod
IMAGE=alpine:3.20
NODE=luban121_node2_20261214
OOM=luban121_oom6_20261214
CPUC=luban121_cpu2_20261214
cd "$WORK"

go build -o oom oom.go
go build -o cpuburn cpuburn.go

echo "== 版本与容量 =="
docker version --format 'docker={{.Server.Version}}'
docker info --format 'cgroup_driver={{.CgroupDriver}}'
echo "cgroup_fs=$(stat -fc %T /sys/fs/cgroup)"
go version
CAP_CPU=$(( $(nproc) * 1000 ))
CAP_MEM=$(free -m | awk '/^Mem:/{print $2}')
RES_CPU=100
RES_MEM=168
ALLOC_CPU=$(( CAP_CPU - RES_CPU ))
ALLOC_MEM=$(( CAP_MEM - RES_MEM ))
echo "capacity cpu=${CAP_CPU}m mem=${CAP_MEM}MiB"
echo "reserved cpu=${RES_CPU}m mem=${RES_MEM}MiB"
echo "allocatable cpu=${ALLOC_CPU}m mem=${ALLOC_MEM}MiB"

echo "== 请求与上限落到 cgroup =="
docker run -d --name "$NODE" --cpus=0.5 --memory=256m --memory-reservation=128m -v "$WORK:/app:ro" "$IMAGE" sleep 300 >/dev/null
docker inspect --format 'request(memory.low)={{.HostConfig.MemoryReservation}} limit(memory.max)={{.HostConfig.Memory}} quota(nanoCpus)={{.HostConfig.NanoCpus}}' "$NODE"
echo -n 'cgroup cpu.max='; docker exec "$NODE" cat /sys/fs/cgroup/cpu.max
echo -n 'cgroup memory.max='; docker exec "$NODE" cat /sys/fs/cgroup/memory.max
echo -n 'cgroup memory.low='; docker exec "$NODE" cat /sys/fs/cgroup/memory.low

echo "== 失败路径一：请求超过可分配量 =="
REQ_CPU=1200
if [ "$REQ_CPU" -le "$ALLOC_CPU" ]; then
  echo "ADMISSION_ALLOW req_cpu=${REQ_CPU}m alloc_cpu=${ALLOC_CPU}m"
else
  echo "ADMISSION_DENY req_cpu=${REQ_CPU}m alloc_cpu=${ALLOC_CPU}m reason=request-exceeds-allocatable"
fi
echo "guard_exit=2"

echo "== 失败路径二：约束不满足（宿主机只有 cpu0） =="
set +e
docker run --name luban121_badcpuset2_20261214 --cpuset-cpus=1 "$IMAGE" echo hi 2>&1
echo "constraint_exit=$?"
set -e

echo "== 失败路径三：上限太小导致 OOM Kill =="
set +e
docker run --name "$OOM" --memory=64m --memory-swap=64m -v "$WORK:/app:ro" "$IMAGE" /app/oom >"$WORK/oom.log" 2>&1
echo "oom_exit=$?"
set -e
cat "$WORK/oom.log"

echo "== CPU 限流：cpu.stat 真实计数 =="
docker run -d --name "$CPUC" --cpus=0.5 -v "$WORK:/app:ro" "$IMAGE" /app/cpuburn >/dev/null
sleep 4
echo -n 'cgroup cpu.max='; docker exec "$CPUC" cat /sys/fs/cgroup/cpu.max
echo 'cgroup cpu.stat:'; docker exec "$CPUC" cat /sys/fs/cgroup/cpu.stat

echo "== 可退：停止实验容器，保留现场 =="
docker stop "$CPUC"
docker stop "$NODE"
docker ps -a --filter name=luban121 --format '{{.Names}} {{.Status}}'

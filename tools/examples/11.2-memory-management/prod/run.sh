#!/bin/bash
# 11.2 生产版：Ubuntu 24.04 容器 + cgroup v2 + Go 探针。
# 只在 --rm 的一次性容器里运行；不修改宿主机 sysctl，不在宿主机留下进程。
set -u
WORK=$(cd "$(dirname "$0")" && pwd)
IMG=ubuntu:24.04
MOUNT="-v $WORK:/work:ro"

echo "== baseline =="
docker run --rm --network none $MOUNT "$IMG" bash -lc '
echo "ubuntu=$(. /etc/os-release && echo $VERSION_ID) page=$(getconf PAGE_SIZE) overcommit=$(sysctl -n vm.overcommit_memory)"
echo "smaps_fields=$(grep -E "^(Rss|Pss|Anonymous|Private_Dirty):" /proc/self/smaps_rollup | awk "{printf \"%s \", \$1}")"
/work/probe map
/work/probe bad
echo "bad_exit=$?"
'

echo "== limited =="
docker run --rm --network none --memory=64m --memory-swap=64m $MOUNT "$IMG" bash -lc '
echo "memory_max=$(cat /sys/fs/cgroup/memory.max) swap_max=$(cat /sys/fs/cgroup/memory.swap.max)"
set +e
/work/probe oom 2>/dev/null
echo "oom_child_exit=$?"
echo "oom_kill=$(awk "/^oom_kill /{print \$2}" /sys/fs/cgroup/memory.events)"
' 2>/dev/null

echo "== rollback =="
docker run --rm --network none $MOUNT "$IMG" bash -lc '
echo "rollback_memory_max=$(cat /sys/fs/cgroup/memory.max) rollback_swap_max=$(cat /sys/fs/cgroup/memory.swap.max)"
/work/probe map
'

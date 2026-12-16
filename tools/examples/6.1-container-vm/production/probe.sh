#!/bin/bash
# 生产版验证脚本：远程 Ubuntu 24.04.1 / Docker 29.10.2 / busybox:1.36
# 只创建 luban61-* 临时容器，全部 --rm；不删除、不修改远程任何既有内容。
# 跑法：ssh root@<host> 'bash -s' < production/probe.sh
set -u

echo "### 0 环境与版本"
uname -r
docker version --format 'Docker {{.Server.Version}}'
docker image inspect busybox:1.36 --format 'busybox {{.Id}}' | cut -c1-20

echo "### 1 共享内核：宿主与容器 uname -r 逐字相同"
echo -n 'host    : '; uname -r
echo -n 'container: '; docker run --rm --name luban61-probe-kernel busybox:1.36 uname -r

echo "### 2 同一进程两个 PID：从宿主侧与容器侧读同一个进程"
docker run -d --name luban61-probe-pair busybox:1.36 sleep 180 >/dev/null
HPID=$(docker inspect -f '{{.State.Pid}}' luban61-probe-pair)
echo "docker inspect 给出的宿主 PID: $HPID"
echo "-- 从宿主读 /proc/$HPID/status --"
grep -E '^(Name|NSpid|NStgid):' /proc/$HPID/status
echo "-- 从容器内读 /proc/1/status --"
docker exec luban61-probe-pair sh -c 'grep -E "^(Name|NSpid|NStgid):" /proc/1/status'
echo "-- 宿主 ps 看到的就是它 --"
ps -p "$HPID" -o pid,ppid,comm,args
docker rm -f luban61-probe-pair >/dev/null

echo "### 3 cgroup 视图：容器里看到的是自己的根"
echo -n 'container /proc/self/cgroup: '
docker run --rm --name luban61-probe-cgroup busybox:1.36 cat /proc/self/cgroup

echo "### 4 capabilities：默认 root 只是一串被裁剪的权能"
echo -n 'container CapEff: '
docker run --rm --name luban61-probe-cap busybox:1.36 grep CapEff /proc/self/status
echo -n 'host capsh decode: '
capsh --decode=00000000a80425fb 2>&1 | head -1

echo "### 5 失败路径一：默认容器改 hostname 被拒"
docker run --rm --name luban61-probe-hostname busybox:1.36 hostname container-x 2>&1; echo "exit=$?"

echo "### 6 失败路径二：默认容器写内核参数被拒"
docker run --rm --name luban61-probe-sysctl busybox:1.36 sysctl -w vm.swappiness=10 2>&1; echo "exit=$?"

echo "### 7 PID 视图：同一个内核，换个参数就看见宿主全部进程"
echo "-- 默认 --"
docker run --rm --name luban61-probe-pid busybox:1.36 ps -ef 2>/dev/null | head -4
echo "-- --pid=host --"
docker run --rm --pid=host --name luban61-probe-pidhost busybox:1.36 ps -ef 2>/dev/null | head -4

echo "### 8 收尾：临时容器已随 --rm 清掉，既有容器数量不变"
docker ps -a --filter 'name=luban61-probe' --format '{{.Names}}' | wc -l

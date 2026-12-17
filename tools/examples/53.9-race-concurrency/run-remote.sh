#!/bin/sh
# 在远程 Ubuntu 的 golang:1.27.1-bookworm 容器里跑完全部路径。
# 用法：sh run-remote.sh <远程目录，默认 /root/luban539-20261216>
set -u
REMOTE_DIR="${1:-/root/luban539-20261216}"
IMAGE="golang:1.27.1-bookworm"
GO="/usr/local/go/bin/go"

echo "=== 环境 ==="
$GO version
$GO env CGO_ENABLED GOOS GOARCH
gcc --version | head -1
echo "nproc=$(nproc)"

echo
echo "=== 路径1：有竞态版本，-race 抓到 DATA RACE（期望 rc=1）==="
cd /src
$GO test -race -count=1 -run TestCounterParallel ./counter 2>&1
echo "PATH1_RC=$?"

echo
echo "=== 路径1b：有竞态版本，不带 -race 也可能丢更新 ==="
$GO test -count=1 -run TestCounterParallel ./counter 2>&1
echo "PATH1B_RC=$?"

echo
echo "=== 路径2：atomic 修复版，-race -count=10 全绿（期望 rc=0）==="
$GO test -race -count=10 -run TestCounterParallel ./counterfixed 2>&1
echo "PATH2_RC=$?"

echo
echo "=== 路径3：synctest 假时钟，0.00 秒跑完 1 分钟防抖（期望 rc=0）==="
$GO test -race -count=1 -v ./synctest 2>&1
echo "PATH3_RC=$?"

echo
echo "=== 路径3b：对照——不用 synctest，真等 2 秒的墙钟时间 ==="
cd /src && $GO test -c -o /tmp/synctest.test ./synctest 2>&1 && \
  /tmp/synctest.test -test.v -test.run TestBubbleTimeWarp 2>&1
echo "PATH3B_RC=$?"

echo
echo "=== 路径4：压力组合 -count -cpu -shuffle（修复版，期望 rc=0）==="
cd /src
$GO test -race -count=5 -cpu=1,2,4 -shuffle=on -timeout=60s ./counterfixed 2>&1
echo "PATH4_RC=$?"

echo
echo "=== 路径5：死锁，-timeout=2s 打印 goroutine dump（期望 rc=1）==="
cd /src
LUBAN539_DEADLOCK=1 $GO test -timeout=2s -run TestDeadlock ./deadlock 2>&1 | head -60
echo "PATH5_RC=${PIPESTATUS[0]}"

echo
echo "=== 路径6：goleak 抓泄漏（期望 rc=1）==="
cd /src/leak
$GO test -count=1 -v ./... 2>&1 | head -60
echo "PATH6_RC=${PIPESTATUS[0]}"

echo
echo "=== 路径7：可退——只跑核心包，把压力/死锁/泄漏移出 PR（期望 rc=0）==="
cd /src
$GO test -race -count=1 ./counterfixed ./synctest 2>&1
echo "PATH7_RC=$?"

echo "=== ALL DONE ==="

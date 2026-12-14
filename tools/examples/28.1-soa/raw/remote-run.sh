#!/bin/sh
# 只读/只写自己的 /tmp/luban281-soa；不删除远程任何对象。
set -u
WORK=/tmp/luban281-soa
ADDR=127.0.0.1:38081
cd "$WORK" || exit 1

echo "=== 环境 ==="
echo "\$ uname -srm"; uname -srm
echo "\$ go version"; go version

echo "=== 原理版：默认 ==="
echo "\$ go run ."
go run .

echo "=== 原理版：契约不匹配（失败路径）==="
echo "\$ go run . -client v0"
go run . -client v0
printf 'rc=%s\n' "$?"

echo "=== 生产版：服务未启动（失败路径）==="
echo "\$ ./server-linux -mode client -addr $ADDR -call coarse"
./server-linux -mode client -addr "$ADDR" -call coarse
printf 'rc=%s\n' "$?"

echo "=== 生产版：服务 v2 启动 ==="
echo "\$ ./server-linux -mode server -addr $ADDR -schema v2 -step-ms 3 &"
./server-linux -mode server -addr "$ADDR" -schema v2 -step-ms 3 >server-v2.log 2>&1 &
PID2=$!
sleep 1
cat server-v2.log

echo "=== 粗粒度：v1 客户端调用 v2 服务 ==="
echo "\$ ./server-linux -mode client -addr $ADDR -call coarse"
./server-linux -mode client -addr "$ADDR" -call coarse
printf 'rc=%s\n' "$?"

echo "=== 细粒度：7 次独立调用 ==="
echo "\$ ./server-linux -mode client -addr $ADDR -call fine -step-ms 3"
./server-linux -mode client -addr "$ADDR" -call fine -step-ms 3
printf 'rc=%s\n' "$?"

echo "=== 契约不符：多余字段（失败路径）==="
echo "\$ ./server-linux -mode client -addr $ADDR -call badfield"
./server-linux -mode client -addr "$ADDR" -call badfield
printf 'rc=%s\n' "$?"

echo "=== v2 客户端：新增必填字段 ==="
echo "\$ ./server-linux -mode client -addr $ADDR -call v2"
./server-linux -mode client -addr "$ADDR" -call v2
printf 'rc=%s\n' "$?"

echo "=== 可退：切回 v1 服务，v1 客户端恢复 ==="
kill "$PID2"
sleep 1
./server-linux -mode server -addr "$ADDR" -schema v1 -step-ms 3 >server-v1.log 2>&1 &
PID1=$!
sleep 1
cat server-v1.log
echo "\$ ./server-linux -mode client -addr $ADDR -call coarse"
./server-linux -mode client -addr "$ADDR" -call coarse
printf 'rc=%s\n' "$?"
echo "\$ ./server-linux -mode client -addr $ADDR -call v2（应被拒）"
./server-linux -mode client -addr "$ADDR" -call v2
printf 'rc=%s\n' "$?"
kill "$PID1"

echo "=== 服务端日志 ==="
cat server-v2.log
cat server-v1.log

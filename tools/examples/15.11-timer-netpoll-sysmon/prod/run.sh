#!/bin/sh
# 只在本机回环起进程、只在当前目录写 probe 二进制；不删除任何已有文件。
GO111MODULE=off go build -o probe probe.go || exit 1
echo "env: $(go version) / $(uname -s) $(uname -m)"

echo "--- normal: 20ms 后收到 ping ---"
./probe normal 2>/dev/null | grep '^mode='

echo "--- timeout: 不发字节，等 250ms deadline ---"
./probe timeout 2>/dev/null | grep '^mode='

echo "--- eof: 对端直接关连接 ---"
./probe eof 2>/dev/null | grep '^mode='

echo "--- snapshot: Read 阻塞时的 goroutine 栈 ---"
./probe snapshot 2>/dev/null | grep -E 'goroutine [0-9]+ \[IO wait\]|internal/poll\.\(\*FD\)\.Read|net\.\(\*conn\)\.Read' | head -4

echo "--- schedtrace: GODEBUG=schedtrace=100 的调度行（取前两条） ---"
GODEBUG=schedtrace=100 ./probe timeout 2>&1 >/dev/null | grep '^SCHED' | head -2

echo "--- schedtrace=abc: 无效值被静默忽略（两端一致） ---"
out=$(GODEBUG=schedtrace=abc ./probe normal 2>&1); rc=$?
echo "exit=$rc first_line=$(echo "$out" | head -1)"

echo "--- asynctimerchan=1: 同一命令在 Go 1.27 与 Go 1.24 的分叉 ---"
out=$(GODEBUG=asynctimerchan=1 ./probe normal 2>&1); rc=$?
echo "exit=$rc first_line=$(echo "$out" | head -1)"

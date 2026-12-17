#!/bin/sh
# 观察阻塞在 read 上的进程的 /proc/<pid>/syscall 入口快照
mkfifo /tmp/luban-syscall-fifo
exec 3<>/tmp/luban-syscall-fifo
cat <&3 &
p=$!
sleep 0.2
echo "pid=$p"
echo "== syscall =="
cat /proc/$p/syscall
echo "== state =="
grep -E "^(State|Name)" /proc/$p/status
kill $p

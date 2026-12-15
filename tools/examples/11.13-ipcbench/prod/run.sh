#!/usr/bin/env bash
# 远程 Ubuntu 生产实验：只写本脚本所在目录，不删除远程任何已有内容。
set -u
cd "$(dirname "$0")"
echo "=== env ==="
uname -a
grep -E '^(NAME|VERSION)=' /etc/os-release
go version
echo "nproc=$(nproc)"
echo "pipe-max-size=$(cat /proc/sys/fs/pipe-max-size)"
echo "PIPE_BUF=$(getconf PIPE_BUF /dev/shm)"
echo "unix_max_dgram_qlen=$(sysctl -n net.unix.max_dgram_qlen)"

mkdir -p bin
go build -o bin/bench ./bench
go build -o bin/dgram ./dgram
go build -o bin/sig ./sig

echo "=== latency 1B ==="
for k in pipe unix tcp shm; do
  if [ "$k" = shm ]; then nn=400; else nn=2000; fi
  ./bin/bench -kind "$k" -mode lat -size 1 -n "$nn" || echo "lat $k exit=$?"
done

echo "=== throughput 64KiB ==="
for k in pipe unix tcp shm; do
  if [ "$k" = shm ]; then nn=200; else nn=2000; fi
  ./bin/bench -kind "$k" -mode tput -size 65536 -n "$nn" || echo "tput $k exit=$?"
done

echo "=== pipe capacity ==="
go run ../pipesize

echo "=== dgram drop ==="
./bin/dgram -n 20 || echo "dgram exit=$?"

echo "=== signal coalescing ==="
./bin/sig || echo "signal exit=$?"

echo "=== shm partner crash ==="
./bin/bench -kind shm -mode crash -size 1 || echo "crash exit=$?"

echo "=== rollback to pipe ==="
./bin/bench -kind pipe -mode lat -size 1 -n 2000 || echo "rollback exit=$?"

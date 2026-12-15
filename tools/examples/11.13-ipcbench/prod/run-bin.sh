#!/bin/sh
# 本地 Docker（Linux 容器）用预编译二进制跑同一组实验；不改动容器以外内容。
set -u
cd "$(dirname "$0")/.."
echo "=== env ==="
uname -a
grep -E '^(NAME|VERSION)=' /etc/os-release
echo "nproc=$(nproc)"
echo "pipe-max-size=$(cat /proc/sys/fs/pipe-max-size)"
echo "PIPE_BUF=$(getconf PIPE_BUF /dev/shm)"
echo "unix_max_dgram_qlen=$(sysctl -n net.unix.max_dgram_qlen)"

echo "=== latency 1B ==="
for k in pipe unix tcp shm; do
  if [ "$k" = shm ]; then nn=4000; else nn=2000; fi
  ./bin-linux/bench -kind "$k" -mode lat -size 1 -n "$nn" || echo "lat $k exit=$?"
done

echo "=== throughput 64KiB ==="
for k in pipe unix tcp shm; do
  if [ "$k" = shm ]; then nn=400; else nn=2000; fi
  ./bin-linux/bench -kind "$k" -mode tput -size 65536 -n "$nn" || echo "tput $k exit=$?"
done

echo "=== pipe capacity ==="
./bin-linux/pipesize

echo "=== dgram drop 20 ==="
./bin-linux/dgram -n 20 || echo "dgram exit=$?"

echo "=== dgram drop 1200 ==="
./bin-linux/dgram -n 1200 || echo "dgram exit=$?"

echo "=== signal coalescing ==="
./bin-linux/sig || echo "signal exit=$?"

echo "=== shm partner crash ==="
./bin-linux/bench -kind shm -mode crash -size 1 || echo "crash exit=$?"

#!/usr/bin/env bash
# 在远程 Ubuntu 上采集 11.6 的真实证据。只创建本目录内的文件，不改动系统配置。
set -u
cd "$(dirname "$0")" || exit 1
export LC_ALL=C

echo "== environment =="
sed -n '1,2p' /etc/os-release
uname -r
go version
perf --version
numactl --version | head -n 1
echo "== topology =="
lscpu | grep -E '^(Architecture|CPU\(s\)|Thread\(s\) per core|Core\(s\) per socket|Socket\(s\)|NUMA node\(s\)|L1d cache|L1i cache|L2 cache|L3 cache):'
printf 'l1d_line_bytes='
getconf LEVEL1_DCACHE_LINESIZE
echo "== numa hardware =="
numactl -H
if command -v numastat >/dev/null 2>&1; then
  echo "== numastat self =="
  numastat -p $$ | sed -n '1,8p'
else
  echo "== numastat self =="
  echo "numastat unavailable"
fi

echo "== build =="
go build -o workload workload.go
printf 'build_exit=%d\n' "$?"

echo "== workload sanity (1MiB) =="
./workload -mode seq -n 1048576
./workload -mode shuffle -n 1048576

echo "== perf: sequential 64MiB =="
perf stat -e cache-misses,cache-references,instructions,cycles ./workload -mode seq -n 8388608 2>&1

echo "== perf: shuffled 64MiB =="
perf stat -e cache-misses,cache-references,instructions,cycles ./workload -mode shuffle -n 8388608 2>&1

echo "== numa bind: node0 =="
numactl --cpunodebind=0 --membind=0 ./workload -mode seq -n 1048576
printf 'good_bind_exit=%d\n' "$?"

echo "== numa bind: missing node1 =="
set +e
numactl --membind=1 ./workload -mode seq -n 1048576 >/dev/null 2>bad-node.err
rc=$?
set -e
printf 'bad_node_exit=%d\n' "$rc"
sed -n '1,4p' bad-node.err

echo "== unsupported counter: LLC-load-misses =="
perf stat -e LLC-load-misses ./workload -mode seq -n 1048576 2>&1 | grep -E 'not supported|LLC-load-misses|cycles|Performance' || true

echo "== bad flag: mode=bogus =="
set +e
./workload -mode bogus -n 1048576 >/dev/null 2>bad-mode.err
rc=$?
set -e
printf 'bad_mode_exit=%d\n' "$rc"
sed -n '1,2p' bad-mode.err

echo "== rollback fallback =="
echo "trigger: good_bind_exit!=0 or visible NUMA nodes<2; run without numactl"
./workload -mode seq -n 1048576
printf 'fallback_exit=%d\n' "$?"

echo "== c2c boundary =="
printf 'visible_cpus=%s\n' "$(nproc)"
echo "unverified: false sharing needs at least two physical cores writing different fields of one cache line"

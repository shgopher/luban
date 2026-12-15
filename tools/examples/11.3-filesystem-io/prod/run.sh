#!/bin/sh
# 生产版跑法：在 Linux 上 sh run.sh；输出重定向到 raw/*.txt 留证。
# 只写 WORKDIR 自建目录，不改 /etc、不改 sysctl、不删任何文件。
set -u
WORKDIR=${WORKDIR:-$(pwd)/run-artifacts}
DEV=${DEV:-loop0}
mkdir -p "$WORKDIR"
go build -o "$WORKDIR/io-prog" .

echo '$ uname -r'
uname -r
echo '$ go version'
go version
echo '$ docker version --format ... (if present)'
docker version --format '{{.Server.Version}}' 2>/dev/null || echo '(none)'

echo '$ ./io-prog buffered "$WORKDIR"'
"$WORKDIR/io-prog" buffered "$WORKDIR"
echo "exit=$?"
echo '$ ./io-prog synced "$WORKDIR"'
"$WORKDIR/io-prog" synced "$WORKDIR"
echo "exit=$?"
echo '$ ./io-prog direct "$WORKDIR"'
"$WORKDIR/io-prog" direct "$WORKDIR"
echo "exit=$?"
echo '$ ./io-prog full'
"$WORKDIR/io-prog" full
echo "exit=$?"

echo '$ strace -e trace=fsync,fdatasync ./io-prog buffered/synced'
strace -e trace=fsync,fdatasync -o "$WORKDIR/trace-buffered.txt" "$WORKDIR/io-prog" buffered "$WORKDIR" >/dev/null 2>&1
strace -e trace=fsync,fdatasync -o "$WORKDIR/trace-synced.txt" "$WORKDIR/io-prog" synced "$WORKDIR" >/dev/null 2>&1
echo "fsync-calls buffered=$(grep -c 'fsync(' "$WORKDIR/trace-buffered.txt") synced=$(grep -c 'fsync(' "$WORKDIR/trace-synced.txt")"

echo '$ strace -e trace=write ./io-prog buffered | 统计 4096 字节写'
strace -e trace=write -o "$WORKDIR/trace-write.txt" "$WORKDIR/io-prog" buffered "$WORKDIR" >/dev/null 2>&1
echo "write4096-calls=$(grep -c ', 4096) = 4096' "$WORKDIR/trace-write.txt")"

echo '$ cat /sys/block/'"$DEV"'/queue/scheduler'
cat "/sys/block/$DEV/queue/scheduler"
echo '$ iostat -x 1 1 (样本，数值会漂)'
iostat -x 1 1 | head -8
echo 'rollback: no system setting changed; all artifacts stay in WORKDIR; processes exit by themselves'

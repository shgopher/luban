#!/usr/bin/env bash
# 生产版：在真实 Ubuntu 主机上用 klauspost/reedsolomon v1.14.2 编码 128MiB 文件，
# 演示坏 2 块可恢复、坏 4 块失败、坏块被校验发现、从备份回滚四条路径。
# 只在脚本自建目录内移动 / 写入文件；不触碰目录外的任何文件。
set -u
R=/root/luban-10.7-verify-20261214/run-final
mkdir -p "$R/data" "$R/backup"
cd "$(dirname "$0")"

echo "== 环境 =="
cat /etc/os-release | grep -E '^(PRETTY_NAME|VERSION_ID)='
go version
echo "reedsolomon pinned: $(grep 'klauspost/reedsolomon' go.mod | head -1)"

echo
echo "== 0. 造一个 128MiB 的真实文件 =="
dd if=/dev/urandom of="$R/src.bin" bs=1M count=128 status=none
echo '$ sha256sum src.bin'
sha256sum "$R/src.bin"

echo
echo "== 1. 编码 EC 8+3 =="
go build -o "$R/ecdemo" . || exit 9
echo '$ ./ecdemo encode src.bin data 8 3'
"$R/ecdemo" encode "$R/src.bin" "$R/data" 8 3
echo '$ ls -lh data/'
ls -lh "$R/data" | tail -n +2
echo '$ cp -a data/. backup/   # 留一份干净分片，供回滚'
cp -a "$R/data/." "$R/backup/"

echo
echo "== 2. 失败路径 A：坏 2 块（<= m=3），应能重建 =="
mv "$R/data/shard_03.bin" "$R/data/shard_03.bin.lost"
mv "$R/data/shard_07.bin" "$R/data/shard_07.bin.lost"
echo '$ ./ecdemo verify data 8 3'
"$R/ecdemo" verify "$R/data" 8 3; echo "exit=$?"
echo '$ ./ecdemo rebuild data rebuilt-2lost.bin 8 3'
"$R/ecdemo" rebuild "$R/data" "$R/rebuilt-2lost.bin" 8 3; echo "exit=$?"
echo '$ sha256sum rebuilt-2lost.bin'
sha256sum "$R/rebuilt-2lost.bin"

echo
echo "== 3. 回滚：从备份拷回全部分片 =="
echo '$ cp -a backup/. data/'
cp -a "$R/backup/." "$R/data/"
echo '$ ./ecdemo verify data 8 3'
"$R/ecdemo" verify "$R/data" 8 3; echo "exit=$?"

echo
echo "== 4. 失败路径 B：坏 4 块（> m=3），应失败 =="
for i in 01 02 03 08; do mv "$R/data/shard_${i}.bin" "$R/data/shard_${i}.bin.lost"; done
echo '$ ./ecdemo rebuild data rebuilt-4lost.bin 8 3'
"$R/ecdemo" rebuild "$R/data" "$R/rebuilt-4lost.bin" 8 3; echo "exit=$?"

echo
echo "== 5. 回滚后再制造 1 个静默坏块（内容被改但文件还在） =="
cp -a "$R/backup/." "$R/data/"
printf 'X' | dd of="$R/data/shard_04.bin" bs=1 seek=1024 conv=notrunc status=none
echo '$ ./ecdemo verify data 8 3'
"$R/ecdemo" verify "$R/data" 8 3; echo "exit=$?"
echo '$ mv shard_04.bin shard_04.bin.corrupt   # 把坏块当缺失块处理'
mv "$R/data/shard_04.bin" "$R/data/shard_04.bin.corrupt"
echo '$ ./ecdemo rebuild data rebuilt-corrupt.bin 8 3'
"$R/ecdemo" rebuild "$R/data" "$R/rebuilt-corrupt.bin" 8 3; echo "exit=$?"
echo '$ sha256sum rebuilt-corrupt.bin'
sha256sum "$R/rebuilt-corrupt.bin"

echo
echo "== 6. 可退：恢复备份并复核 =="
echo '$ cp -a backup/. data/'
cp -a "$R/backup/." "$R/data/"
echo '$ ./ecdemo verify data 8 3'
"$R/ecdemo" verify "$R/data" 8 3; echo "exit=$?"
echo '$ find data -name "*.lost" -o -name "*.corrupt" | wc -l'
find "$R/data" -name '*.lost' -o -name '*.corrupt' | wc -l

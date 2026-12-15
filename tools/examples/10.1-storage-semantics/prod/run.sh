#!/bin/bash
# 10.1 生产版：远程 Ubuntu 24.04.1 上真实的块 / 文件(NFS) / 对象(SeaweedFS S3) 语义。
# 前置：nfs-kernel-server 已安装并挂载 /mnt/luban101-nfs；SeaweedFS 4.57 以 systemd 服务运行在 8333；
#       mc RELEASE.2025-08-13T08-35-41Z 在 /opt/luban-10.1/bin/mc。见 README。
set +e
export LANG=C
echo '## ENV'
uname -sr
. /etc/os-release; echo "OS: $PRETTY_NAME"
echo "nfs-kernel-server: $(dpkg-query -W -f='${Version}' nfs-kernel-server)"
echo "fio: $(fio --version)"
echo "mc: $(/opt/luban-10.1/bin/mc --version | head -1)"
echo "weed: $(/opt/luban-10.1/weed version | grep '^version')"
go version

echo '## BLOCK: setup'
truncate -s 1G /opt/luban-10.1/block.img
LOOP=$(losetup -f --show /opt/luban-10.1/block.img)
echo "loop device: $LOOP"
mkfs.ext4 -q -F "$LOOP"
mkdir -p /mnt/luban101-block
mount "$LOOP" /mnt/luban101-block
df -h /mnt/luban101-block | tail -1
echo '## BLOCK: in-place 4 bytes'
printf 'abcdefghijklmnop' | dd of=/mnt/luban101-block/inplace.bin bs=1 seek=1024 conv=notrunc status=none
echo -n 'before: '; od -An -tx1 -j 1024 -N 16 /mnt/luban101-block/inplace.bin | tr -d '\n'; echo
printf 'WXYZ' | dd of=/mnt/luban101-block/inplace.bin bs=1 seek=1028 conv=notrunc status=none
echo -n 'after : '; od -An -tx1 -j 1024 -N 16 /mnt/luban101-block/inplace.bin | tr -d '\n'; echo
echo '## BLOCK: fio 4K randread'
fio --name=r101 --rw=randread --bs=4k --iodepth=32 --numjobs=1 --size=256m --runtime=5 --time_based --direct=1 --filename=/mnt/luban101-block/test.bin --output-format=normal 2>&1 | grep -E '^ *read:|iops=|clat.*avg' | head -5
echo '## BLOCK: bad config'
truncate -s 64M /opt/luban-10.1/raw.img
mkdir -p /mnt/luban101-raw
mount -t ext4 -o loop /opt/luban-10.1/raw.img /mnt/luban101-raw 2>&1 | head -2
echo "mount exit: ${PIPESTATUS[0]}"

echo '## FILE: NFS tree'
mkdir -p /mnt/luban101-nfs/uploads/2026
printf hello > /mnt/luban101-nfs/uploads/2026/a.txt
printf world > /mnt/luban101-nfs/uploads/2026/b.txt
echo '-- ls -R --'
ls -R /mnt/luban101-nfs/uploads/2026
echo '-- stat --'
stat -c '%n %s bytes' /mnt/luban101-nfs/uploads/2026/a.txt /mnt/luban101-nfs/uploads/2026/b.txt
echo '## FILE: metadata 500 files'
mkdir -p /mnt/luban101-nfs/uploads/small
T0=$(date +%s%3N)
for i in $(seq 1 500); do : > "/mnt/luban101-nfs/uploads/small/$i.txt"; done
T1=$(date +%s%3N)
echo "create 500 empty files: $((T1-T0)) ms"
T2=$(date +%s%3N)
N=$(find /mnt/luban101-nfs/uploads/small -type f | wc -l)
T3=$(date +%s%3N)
echo "find $N files: $((T3-T2)) ms (floating)"
echo '## FILE: cross-device rename (Go os.Rename)'
mkdir -p /opt/luban-10.1/prod
cat > /opt/luban-10.1/prod/xdev.go <<'EOF'
package main

import (
	"fmt"
	"os"
)

func main() {
	err := os.Rename("/mnt/luban101-nfs/uploads/2026/b.txt", "/tmp/luban101-b.txt")
	fmt.Printf("os.Rename error: %v\n", err)
}
EOF
cd /opt/luban-10.1/prod && go run xdev.go

echo '## OBJECT: S3 setup'
MC=/opt/luban-10.1/bin/mc
$MC alias set luban http://127.0.0.1:8333 luban101 luban101secret 2>&1 | tail -1
$MC mb --ignore-existing luban/bucket101 2>&1 | tail -1
printf hello > /opt/luban-10.1/v1.txt
printf hellX > /opt/luban-10.1/v2.txt
echo '## OBJECT: PUT / GET / replace / rollback'
$MC cp /opt/luban-10.1/v1.txt luban/bucket101/a.txt >/dev/null 2>&1; echo -n 'GET after PUT v1: '; $MC cat luban/bucket101/a.txt 2>/dev/null; echo
$MC cp /opt/luban-10.1/v2.txt luban/bucket101/a.txt >/dev/null 2>&1; echo -n 'GET after PUT v2: '; $MC cat luban/bucket101/a.txt 2>/dev/null; echo
echo -n 'GET after rollback(PUT v1): '; $MC cp /opt/luban-10.1/v1.txt luban/bucket101/a.txt >/dev/null 2>&1; $MC cat luban/bucket101/a.txt 2>/dev/null; echo
$MC ls luban/bucket101 2>&1 | tail -1
echo '## OBJECT: failures'
curl --noproxy '*' -sS -o /dev/null -w 'PATCH /bucket101/a.txt -> %{http_code}\n' -X PATCH --data X http://127.0.0.1:8333/bucket101/a.txt
$MC cat luban/bucket101/missing.txt 2>&1 | tail -2
echo "mc cat missing exit: ${PIPESTATUS[0]}"
echo '## DONE'

#!/usr/bin/env bash
# 生产版：远程 Ubuntu 上真跑「时间点视图 + 增量备份 + 恢复 + 失败路径 + 回退」
# 只在自建目录 /root/luban104-verify-20261214-v2 里创建文件，不改动云盘、快照服务或既有数据。
set -u
B=/root/luban104-verify-20261214-v2
mkdir -p "$B/data" "$B/restore" "$B/restore-inc-only"

say() { printf '\n### %s\n' "$1"; }
run() { printf '$ %s\n' "$*"; "$@" 2>&1; printf '[rc=%d]\n' "$?"; }

say '0. 环境（版本钉死）'
run uname -a
run sh -c '. /etc/os-release; echo "PRETTY_NAME=$PRETTY_NAME"'
run sh -c 'tar --version | head -1'
run sh -c 'rsync --version | head -1'
run sh -c 'sha256sum --version | head -1'
run sh -c 'stat -f -c %T /'

say '1. 造数据：三份 1 MiB 文件（内容各异且确定，可重跑）'
run sh -c "for n in 1 2 3; do head -c 1048576 /dev/zero | tr '\\0' \"\$n\" > $B/data/f\$n.bin; done"
run sh -c "printf 'orders:1000\\n' > $B/data/meta.txt"
run sh -c "cd $B/data && sha256sum *.bin meta.txt"

say '2. 时间点视图：硬链接树不是快照（写入会同时改到「视图」）'
run sh -c "cp -al $B/data $B/hardlink-view"
run sh -c "printf 'ORDER-NEW\\n' >> $B/data/f2.bin"
run sh -c "cd $B && stat -c '%n inode=%i links=%h' data/f2.bin hardlink-view/f2.bin && sha256sum data/f2.bin hardlink-view/f2.bin"
run sh -c "cd $B && echo '硬链接视图里的 f1 仍是初始值：' && sha256sum data/f1.bin hardlink-view/f1.bin"

say '3. 真备份：GNU tar 全量 + 增量快照文件'
run sh -c "cd $B && tar --listed-incremental=$B/snap.snar -czf $B/full.tgz -C $B/data ."
run sh -c "ls -l $B/full.tgz $B/snap.snar"
run sh -c "cd $B && tar -tzf $B/full.tgz"

say '4. 数据变更后再打增量'
run sh -c "printf 'orders:1001\\n' >> $B/data/meta.txt"
run sh -c "cd $B && tar --listed-incremental=$B/snap.snar -czf $B/inc1.tgz -C $B/data ."
run sh -c "ls -l $B/inc1.tgz"
run sh -c "cd $B && tar -tzf $B/inc1.tgz"

say '5. 恢复：全量 + 增量，落到独立新目录'
run sh -c "cd $B && tar -xzf $B/full.tgz -C $B/restore && tar -xzf $B/inc1.tgz -C $B/restore"
run sh -c "cd $B && sha256sum data/meta.txt restore/meta.txt && cmp data/meta.txt restore/meta.txt"
run sh -c "cd $B && sha256sum data/f1.bin restore/f1.bin && cmp data/f1.bin restore/f1.bin"

say '6. 失败路径 A：目标目录不存在，tar 直接报错退出'
run sh -c "tar -xzf $B/inc1.tgz -C $B/no-such-dir"

say '7. 失败路径 B：只解增量、没有全量基线，得到半份数据'
run sh -c "cd $B && tar -xzf $B/inc1.tgz -C $B/restore-inc-only"
run sh -c "cd $B && ls -la restore-inc-only && printf 'f1.bin 是否落到只解增量的目录：'; test -f restore-inc-only/f1.bin && echo YES || echo NO"

say '8. 失败路径 C：ext4 上请求 reflink 快照'
run cp --reflink=always "$B/data/f1.bin" "$B/reflink.bin"

say '9. 可退：恢复目录是独立副本，不覆盖生产数据；dry-run 先看清单'
run sh -c "cd $B && tar -tzf $B/full.tgz | head -5 && sha256sum data/meta.txt"
run sh -c "cd $B && mv restore restore-verified && echo '已把恢复目录改名为 restore-verified，原 data/ 未被覆盖'"
run sh -c "cd $B && sha256sum data/meta.txt"

say '10. 生成物指纹'
run sh -c "cd $B && sha256sum full.tgz inc1.tgz snap.snar"

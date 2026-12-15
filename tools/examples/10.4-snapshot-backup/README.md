# 10.4 快照与备份 · 示例区

对应节：[10.4 快照与备份](../../v2/L0-运行时底座/10-存储基础设施/10.4-快照与备份.md)。
本目录只有两份可复跑证据：原理版整数账（双端逐字一致）与生产版 Ubuntu 真备份恢复（单端真实回显）。
不复制云厂商控制台行为；云盘快照 API、对象锁、跨区复制、数据库 PITR 均未验证，缺云账号与真实数据库。

## 原理版：`principle/main.go`

输入固定：100 块 1 TiB 云盘、日变更率 5%、快照保留 7 天（1 全量 + 6 增量）、单流恢复 200 MiB/s。
单价是示例假设（块快照 0.050、对象标准 0.023、对象归档 0.004 美元/GB·月），不是实时报价；改常量即可重跑。

```bash
cd tools/examples/10.4-snapshot-backup/principle
go vet main.go && go run main.go | tee local-stdout.txt
```

本机 Go1.27.1 / darwin arm64 与远程 Go1.24.5 / linux amd64 的 stdout 逐字一致，sha1 `10fd0d116c36acda20c54b0499e91b7b610e6843`。
远程原始回显：`prod/raw/remote-principle-stdout.txt`。
手算核对：100 卷 × 1 TiB × 130% = 130 TiB = 133120 GiB；133120 × 1024 × 0.050 = $6656.00；1 TiB / 200 MiB/s = 5242 秒 ≈ 87.4 分钟。

## 生产版：`prod/demo.sh`

真实环境：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / GNU tar 1.35 / rsync 3.2.8 / coreutils 9.4 / ext4。
脚本只在自建目录 `/root/luban104-verify-20261214-v2` 里创建文件，不改动云盘、快照服务或既有数据；重跑请自行换目录名或改脚本里的 `B` 变量，不要清理别人的文件。

覆盖路径：

1. 造三份 1 MiB 数据与一份小元数据；
2. `cp -al` 硬链接树反例：追加一行后源和「视图」inode 相同、sha256 相同；
3. GNU tar 全量 + 增量：`full.tgz` 3439 B、`inc1.tgz` 188 B，增量包只含 `meta.txt`；
4. 恢复到独立目录，`sha256sum` 与 `cmp` 对账通过；
5. 三条失败路径：目标目录不存在 rc=2；只解增量缺基线得到半份数据；ext4 上 `cp --reflink=always` rc=1；
6. 可退：恢复目录改名 `restore-verified`，源目录 `data/meta.txt` 校验和前后不变。

完整回显：`prod/raw/remote-demo.txt`（134 行，sha1 `d9948c6b96c0b0e38f586c948ddc9f3536bb3506`）。
生成物 sha256 与目录结构都在回显第 10 步；时间戳、inode 号会漂，正文只引用不漂移的判据（rc、校验和、文件名、字节量级）。

## 未验证清单

- `fio` 有快照 / 无快照写放大压测：本机 macOS 与远程 Ubuntu 都没装 `fio`，也没有可打快照的块设备。
- 云盘快照 API、对象锁 / WORM、MFA delete、跨区复制：无云账号与对应权限。
- 数据库 PITR 与崩溃一致恢复：无真实数据库实例，只有原理版账本和 tar 的文件级恢复。

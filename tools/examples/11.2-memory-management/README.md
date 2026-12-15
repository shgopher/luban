# 11.2 内存管理与虚拟内存：可复跑示例

对应正文：[11.2 内存管理与虚拟内存](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.2-内存管理与虚拟内存.md)。

## 原理版（`principle/main.go`）

模型钉死：x86-64、4KiB 页、四级页表、每级 512 项；不读宿主机页大小，因此 macOS / Linux 结果相同。

```bash
cd tools/examples/11.2-memory-management/principle
go vet main.go && go run main.go
```

真实回显（本机 Go 1.27.1/darwin arm64 与远程 Go 1.24.5/linux amd64 逐字一致，sha1 `4e2c1098b76dc63610dc69cbbce995f49fe7f6b4`，见 `raw/principle-local.txt`、`raw/principle-remote.txt`）：

```text
model=x86-64 page=4KiB levels=4 entries_per_table=512
region=8MiB pages=2048 pte_tables=4 small_entries=2054
huge=2MiB huge_pages=4 huge_entries=6 saved=2048
touches=10 minor=5 major=2 mapped=3
```

手账：8MiB / 4KiB = 2048 页；2048 个 PTE 要 4 张 PTE 表（每张 512 项）；4 个 PMD 项、1 个 PUD 项、1 个 PGD 项，共 `2048+4+1+1=2054` 项。2MiB 大页只需 `4+1+1=6` 项，省 2048 项。十次访问中 id 1/11/21/2/22/3/12 各同页重复三次，首次触发 5 次 minor、2 次 major，其余 3 次已映射。

## 生产版（`prod/`）

真实组件：Ubuntu 24.04 容器（镜像摘要 `sha256:168a88cc61bdd95c8f871e3903d4e0a525e340c2b28a70dadd6d1503ecc7c391`）、cgroup v2、Go 静态探针。本机 Docker 29.9.2（arm64，内核 7.0.14-linuxkit），远程 Docker 29.10.2（amd64，内核 6.8.0-48-generic）。

```bash
cd tools/examples/11.2-memory-management/prod
GOOS=linux go build -o probe probe.go   # 两端各自按本机架构编译
bash run.sh                             # 三条一次性 --rm 容器：基线 / 限额 / 回退
```

真实回显（两端逐字一致，sha1 `e24ed0504e662dcd59ff0431da66706a95f9f17b`，见 `raw/production-local.txt`、`raw/production-remote.txt`）：

```text
== baseline ==
ubuntu=24.04 page=4096 overcommit=1
smaps_fields=Rss: Pss: Private_Dirty: Anonymous: 
map_pages=2048 map_ok=yes
rss_delta_ge_pages=yes
minor_fault_delta_ge_pages=yes
bad_mmap_err=ENOMEM
bad_exit=0
== limited ==
memory_max=67108864 swap_max=0
oom_child_exit=137
oom_kill=1
== rollback ==
rollback_memory_max=max rollback_swap_max=max
map_pages=2048 map_ok=yes
rss_delta_ge_pages=yes
minor_fault_delta_ge_pages=yes
```

判据：`map` 先读 `/proc/self/statm` 与 `/proc/self/stat`，`mmap` 8MiB 匿名页后 `MADV_NOHUGEPAGE` 并逐页写 4096 字节，再读一次；RSS 增量与 minor fault 增量都不少于 2048 才算通过。`bad` 申请 2^62 字节，内核直接返回 `ENOMEM`，不触碰内存，不会 OOM。`oom` 在 `--memory=64m --memory-swap=64m` 容器里写 128MiB，子进程被 cgroup 杀掉（`exit=137`，`memory.events` 的 `oom_kill=1`）；无内存限额的回退容器里同样探针正常完成。

环境相关、两端不逐字一致的行放在 `raw/production-env-local.txt` 与 `raw/production-env-remote.txt`：内核版本、THP 模式（`[always]` 对 `always [madvise]`）、`MemAvailable`、`/proc/buddyinfo` 逐阶块数。正文不拿这些绝对值做跨端判定；TLB / major fault 的 `1ns`、`100μs–10ms` 是量级参考，不是本次实测。

远端只创建 `/root/luban112-verify-20261214/{principle,prod}/` 与一次性 `--rm` 容器；未修改宿主机 `sysctl`、未删除任何远程内容。用户提供的口令未使用、未落盘，连接走已配置的公钥认证。

# 11.6 CPU Cache 与 NUMA 示例区

对应正文：[11.6 CPU Cache 与 NUMA：缓存行、伪共享、NUMA](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.6-CPU-Cache与NUMA.md)。

两层演示都在这里：

- `principle/`：纯 Go 整数模型，回答「一次访问碰几行、一次写转移几次所有权」。
- `prod/`：远程 Ubuntu 上的真实 Go 程序 + `perf stat` + `numactl`，回答「真实机器上能看到什么、绑不上怎么退」。

## 原理版：两端逐字一致

命令：

```sh
cd tools/examples/11.6-cache-numa/principle
GO111MODULE=off go run main.go
```

本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64）逐字一致，输出 sha1 = `9d84402f59e7b74c14e8fc751053404df48d05c2`：

```text
assumed_line_bytes=64 elements=64 element_bytes=8 total_bytes=512
sequential lines=8
stride64B  lines=64
pointer    lines=64
false_share writes_per_core=1000000 same_line_transfers=1999999 padded_transfers=0
numa nodes=1 local_access_model=1000 remote_access=unverified
```

原始输出见 `principle/raw-local.txt` 与 `principle/raw-remote.txt`。

## 生产版：远程 Ubuntu 实测

环境钉死：Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，Go 1.24.5 linux/amd64，perf 6.8.12，numactl 2.0.18，x86_64，1 个可见 CPU、1 个 NUMA 节点，L1d 32 KiB、L2 512 KiB、L3 192 MiB，缓存行 64B。

在远程机器的隔离目录运行；脚本只写自己的目录，不改系统配置、不删任何已有文件：

```sh
cd /tmp/luban-11.6/prod
bash run.sh > raw.txt 2>&1
```

关键回显（完整版见 `prod/raw.txt`，sha1 `fe0c56114d9f94deda84eae1a282bdc19bd3092b`）：

```text
mode=seq elements=8388608 bytes=67108864 loops=1 sum=272629760 ns=8202856
            929068      cache-misses                     #    8.32% of all cache refs
          11162097      cache-references
         217557723      instructions                     #    1.64  insn per cycle

mode=shuffle elements=8388608 bytes=67108864 loops=1 sum=272629760 ns=204277514
          13061128      cache-misses                     #   41.80% of all cache refs
          31245601      cache-references
         267632238      instructions                     #    0.52  insn per cycle

bad_node_exit=1
libnuma: Warning: node argument 1 is out of range

   <not supported>      LLC-load-misses

bad_mode_exit=2
bad mode="bogus" (want seq or shuffle)

fallback_exit=0
visible_cpus=1
```

## 浮动与边界

- `ns`、`cache-misses`、IPC 会随机器负载与 perf 采样浮动；本次记录的判据是「顺序访问 miss 比例约 8%，打乱访问约 42%，IPC 从 1.64 掉到 0.52」，不是要求重跑逐字相同。
- 两种访问模式的 `sum=272629760` 逐字一致，说明工作量相同，差异来自访问顺序。
- `numactl --membind=1` 的 `exit=1` 是这台单节点机器上的真实失败路径。
- `LLC-load-misses` 在这台机器上 `<not supported>`；正文只使用 `cache-misses` 与 `cache-references`。
- 伪共享的跨核所有权转移与远程 NUMA 访存延迟**未验证**：本机只有 1 个可见 CPU、1 个 NUMA 节点。原理版给出可手算的转移次数，生产版记录缺少条件；需要至少两个共享末级缓存的物理核、两个 NUMA 节点重跑。

## 可退

触发条件：`numactl` 绑定失败，或 `numactl -H` 只有 1 个节点。退回命令：

```sh
./workload -mode seq -n 1048576
```

本次回显 `fallback_exit=0`，载荷结果与绑定运行时一致：`sum=34078720`。

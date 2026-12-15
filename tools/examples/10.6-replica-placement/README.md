# 10.6-replica-placement：元数据内存账与跨机架副本放置

[10.6 元数据管理与副本放置](../../../v2/L0-运行时底座/10-存储基础设施/10.6-元数据管理与副本放置.md) 的配套代码。目录分三层：`principle/` 是 26 行手算账，`main.go` 是 10 万对象完整仿真，`prod/` 是真实 Hadoop 集群上的生产版。

## 原理版（不依赖任何中间件）

```bash
cd tools/examples/10.6-replica-placement
go run ./principle
```

本机 `go1.27.1 darwin/arm64` 与远程 `go1.24.5 linux/amd64` 输出逐字一致，sha1 均为 `43fce1c0…`：

```text
== 元数据内存账：对象数 × 150B ÷ 1024³ ==
   1000000 个对象 -> 0.14 GiB
  10000000 个对象 -> 1.40 GiB
 100000000 个对象 -> 13.97 GiB

== 3 机架随机放置 ==
3 副本同机架 11.11%；机架故障丢数据 3.70%
故障后仅剩 1 份 22.22%；仍有 ≥2 份 74.07%

== 3 机架 + 机架感知 ==
3 副本同机架 0.00%；机架故障丢数据 0.00%；仍有 ≥2 份 100.00%
```

原始回显：`principle/raw-local.txt`、`principle/raw-remote.txt`。150B/对象是经验量级，不是本机实测值。

## 完整仿真（可选细读）

```bash
go run .
```

10 万对象、固定种子 42，逐项核对组合数与仿真；本机与远程输出逐字一致，sha1 `5d93539f…`。原始回显：`raw/full-local.txt`、`raw/full-remote.txt`；改造前基线另存 `raw/baseline-local.txt`。

## 生产版（真实 Hadoop）

远程环境：Ubuntu 24.04.1 LTS / Linux 6.8.0-48 / OpenJDK 17.0.21.1 / Hadoop 3.3.6。三个 DataNode 分别位于独立 network namespace（10.99.0.11/.12/.13），NameNode 的机架脚本把它们映射为 `/rack-a`、`/rack-b`、`/rack-c`。

```bash
# 在远程执行：先建集群，再采集，最后单独采集故障恢复
bash probe.sh
bash measure.sh
bash failover.sh
```

- `probe.sh` 生成 `hdfs-site.xml`、`rack-topology.sh`，格式化脚本自建的数据目录并启动 1 NN + 3 DN；原始回显 `prod/raw/probe-final.txt`。
- `measure.sh` 写 3MiB 文件（1MiB 块 × 3）、120 个空文件，采集 `fsck`、`dfs -count`、NameNode RSS；原始回显 `prod/raw/raw-final.txt`。
- `failover.sh` 停掉 `/rack-c` 的 DataNode，再恢复；原始回显 `prod/raw/raw-failover.txt`。
- 失败路径：`dfs.replication=5` 但只有 3 个 DN → `Under replicated blocks: 3`，`setrep -w 3` 后归零；源文件不存在 → `put: ... No such file or directory`、exit 1；停 DN → `Live datanodes (2)` / `Dead datanodes (1)` / `Under replicated blocks: 6`。

### 数字会漂的部分

- NameNode RSS 增量（实测 7,808 KiB）含 JVM 堆增长与后台线程开销，**不能**当成「每对象 150B」的实测证据；元数据账只用手算公式。
- `blk_…` 编号、BP ID、块副本顺序、`FSCK ended at` 时间戳每次都不同；正文只引用不变量（3 块、每块 3 副本、三个机架各 1 份、欠副本数归零）。
- 机架感知是 Hadoop 放置器的真实行为；随机放置的 11.11% / 3.70% 来自手算与本地/远程同源仿真，不是在这套三机架集群上跑出来的。
- 远程只在 `/root/luban-10.6-verify-20261214/` 与自建的 `luban06*` 网络设备上写入；未删除任何既有文件、目录、容器或数据，口令未落盘，收尾只停止脚本自己启动的 NameNode。

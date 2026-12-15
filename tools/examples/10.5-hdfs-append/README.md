# 10.5 分布式文件系统 · 两层演示

对应正文：[10.5 分布式文件系统：GFS / HDFS 架构](../../../v2/L0-运行时底座/10-存储基础设施/10.5-分布式文件系统.md)

本目录有两份可独立跑的演示：

| 层 | 文件 | 回答什么 | 环境 |
|---|---|---|---|
| 原理版 | `main.go` | 账本与数据怎么分、300MB 为什么是 3 块、ack 怎么回流 | `go run .`，不需要 Hadoop |
| 生产版 | `production-raw.txt` | 真 HDFS 上块大小、副本不足、追加写、小文件与合并 | Ubuntu 24.04.1 + Hadoop 3.3.6 + OpenJDK 17.0.21.1 |

两层用同一个输入：300MB 逻辑文件、128MB 块、3 副本。生产版只有 1 个 DataNode，所以「3 副本流水线」退化为 1 份本地副本——这一差异在正文里明写，不假装有三条腿。

## 原理版

```bash
cd tools/examples/10.5-hdfs-append
go run .
```

本机回显（`go1.27.1 darwin/arm64`，已存 `raw.txt`）：

```text
写 sales.log-b00: client->A->B->C  ack C<-B<-A<-client
写 sales.log-b01: client->B->C->A  ack A<-C<-B<-client
写 sales.log-b02: client->C->A->B  ack B<-A<-C<-client
账本 files: map[sales.log:[sales.log-b00 sales.log-b01 sales.log-b02]]
账本 blocks: map[sales.log-b00:[A B C] sales.log-b01:[B C A] sales.log-b02:[C A B]]
```

手算：300MB ÷ 128MB = 2 余 44MB → 向上取整 3 块；每块 3 个副本；ack 顺序是数据流的逆序。程序、手算表与输出三处一致。同一份代码在远程 Ubuntu 24.04.1 上用 `go1.24.5 linux/amd64` 复跑，输出逐字一致（见 `raw.txt` 末尾）。

单步动画：[viz/pipeline.html](viz/pipeline.html)，空格 / → 下一步，← 上一步，R 重置；静态兜底图在 `assets/10.5/write-pipeline.svg`。动画与程序用同一组 b00 数据。

## 生产版

在远程 Ubuntu 24.04.1 LTS（1.9GiB 内存、39G 盘、可用 12G）上装 OpenJDK 17.0.21.1，解压官方 `hadoop-3.3.6.tar.gz` 到 `/opt/luban-hadoop/hadoop-3.3.6`，用以下配置（完整原文见正文「生产版」H2）：

- `core-site.xml`：`fs.defaultFS=hdfs://localhost:9820`，`hadoop.tmp.dir=/opt/luban-hadoop/tmp`
- `hdfs-site.xml`：`dfs.namenode.name.dir=/opt/luban-hadoop/data/namenode`，`dfs.datanode.data.dir=/opt/luban-hadoop/data/datanode`，`dfs.replication=3`，`dfs.blocksize=134217728`，`dfs.namenode.http-address=0.0.0.0:9870`，`dfs.permissions.enabled=false`
- `workers`：`localhost`
- `hadoop-env.sh`：设置 `JAVA_HOME`、`HADOOP_LOG_DIR`，以及 root 启动所需的 `HDFS_NAMENODE_USER` 等三个变量

复现顺序：

```bash
export JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
export HADOOP_HOME=/opt/luban-hadoop/hadoop-3.3.6
export HADOOP_CONF_DIR=/opt/luban-hadoop/etc
export PATH=$HADOOP_HOME/bin:$HADOOP_HOME/sbin:$PATH
hdfs namenode -format          # 只在首次、空目录上做
start-dfs.sh
hdfs dfs -ls /                 # 起没起来看这条，不看 jps（本机只装了 JRE）

dd if=/dev/zero of=/tmp/sales.log bs=1M count=300 status=none
hdfs dfs -mkdir -p /data/sales
hdfs dfs -put /tmp/sales.log /data/sales/sales.log
hdfs fsck /data/sales/sales.log -files -blocks -locations
```

关键回显（完整原文在 `production-raw.txt`）：

```text
/data/sales/sales.log 314572800 bytes, replicated: replication=3, 3 block(s):
0. ...blk_1073741825_1001 len=134217728 Live_repl=1
1. ...blk_1073741826_1002 len=134217728 Live_repl=1
2. ...blk_1073741827_1003 len=46137344  Live_repl=1
 Under-replicated blocks:	3 (100.0 %)
```

三条真实路径：

1. 副本不足：`dfs.replication=3` 但只有 1 个 DataNode → 3 块全部 Under replicated；`hdfs dfs -setrep -w 1 /data/sales/sales.log` 后归零。
2. 覆盖写被拒：`hdfs dfs -put /tmp/sales.log /data/sales/sales.log` → `put: ... File exists`；改用 `hdfs dfs -appendToFile`，文件从 314572800 变成 314572823 字节。
3. 小文件：`200 × 1KB` → `hdfs dfs -count` 得 200 文件 / 204800 字节，`fsck` 得 200 块；`hdfs dfs -getmerge /data/small/small-10.5 /tmp/merged.log` 再 put 回去 → 1 文件 / 1 块 / 204800 字节。

## 浮动与未验证

- 块 ID、DataNode 存储 ID、时间戳每次都不一样；块长 134217728 / 134217728 / 46137344 与总量 314572800 是固定的。
- `150B/对象` 是估算用的经验量级，不是这次从 NameNode 实测的堆占用；正文按「估算模型」标注。
- 三节点写入流水线（client→A→B→C 真实 ack）与跨机架放置**未验证**：本机只有 1 个 DataNode、1 个机架。要验证需至少 3 个 DataNode 与机架拓扑脚本；原理版只演示机制，不冒充生产回显。
- 实验留下的目录 `/opt/luban-hadoop/data/*`、`/data/*` 未删除；停止服务用 `stop-dfs.sh`，不需要删数据。

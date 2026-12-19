# 61.1 Hadoop 生态 示例区

对应正文：[61.1 Hadoop 生态：四层分工](../../../v2/L4-组件与技术/61-大数据处理/61.1-Hadoop生态.md)

## 目录

- `data/words.txt`：12 个词的输入，原理版与生产版共用，输出必须一致。
- `principle/`：原理版 Go 程序（存、调、map、shuffle、reduce 的本地模拟）。
- `config/`：Hadoop 3.4.1 单容器配置（core-site / hdfs-site / yarn-site / mapred-site）。
- `stream/`：Hadoop Streaming 的 Go mapper/reducer。
- `bin/stream`：`stream.go` 编译出的 linux 静态二进制（由脚本生成，可删掉重编）。
- `scripts/run.sh`：一键启动容器、跑两个作业、抓失败路径、退出时删容器。
- `raw/`：本次实测的原始回显（正文引用这些文件）。

## 环境

- 实测时间：2026-12-18
- 宿主机：macOS 15.6（arm64），Docker Desktop 29.9.2（4GB 内存的 Docker 虚拟机）
- 镜像：`apache/hadoop:3.4.1`（linux/amd64，在 arm64 上经 Rosetta 转译）、`golang:1.27.1-bookworm`
- 容器限额：2.4GB 内存、3 核；HDFS 副本 1；单容器伪分布式

> 先在远程 Ubuntu 服务器上拉取了同款 `apache/hadoop:3.4.1` 镜像，但该机当时只有 1 核且被其他任务压到负载 20+，容器启动与 JVM 交互极慢；按“远程优先、实在不行本地 Docker”的原则，最终回显来自本地 Docker。命令与配置文件完全相同，换到 Ubuntu Docker 也可直接跑。

## 跑法

### 原理版（任意有 Go 1.21+ 的机器）

```bash
cd principle
go run . ../data/words.txt
```

或没有本机 Go 时用容器：

```bash
docker run --rm -v "$PWD/..:/work" -w /work/principle -e GOCACHE=/tmp/gocache \
  golang:1.27.1-bookworm bash -c 'go run . ../data/words.txt'
```

### 生产版一键复现

```bash
docker pull apache/hadoop:3.4.1
bash scripts/run.sh
```

脚本会：启动 `luban611-hadoop` 容器 → 复制 `config/*.xml` 并把四个 JVM 堆限制到 192MB → 格式化 NameNode → 起 HDFS 与 YARN 四个守护进程 → 跑 12 词 WordCount → 跑 7.2MB 无 combiner Streaming WordCount → 触发两条失败路径 → 退出时删除容器。

只跑某一步时可直接抄正文命令；`scripts/run.sh` 里每个阶段都有对应 `docker exec` 片段。

## 本次真实输出（`raw/`）

- `raw/principle.txt`：原理版输出，总 IO 471 字节 / 输入 67 字节 = 7.03×，词频 `fast=1 hello=4 is=1 spark=5 world=1`。
- `raw/production-small.txt`：Hadoop 3.4.1 WordCount 输出与计数器；输出与原理版逐字一致；`Combine input=12 → output=5`。
- `raw/production-io.txt`：7,200,000 字节输入、无 combiner 的 Streaming 作业；FILE 读 24,000,042 + FILE 写 36,938,711 + HDFS 读 7,204,280 + HDFS 写 26 = 68,143,059 字节 ≈ 9.5× 输入；输出 `hello=800000 spark=400000`。
- `raw/production-failures.txt`：输出目录已存在（255）、输入路径不存在（255）。
- `raw/production-heap-note.txt`：不限堆时 ResourceManager 被 OOM 杀掉后 AM 的连接重试日志。
- `raw/status.txt`、`raw/teardown.txt`：YARN 节点在线回显、退场命令回显。

## 浮动说明

- 作业号、时间戳、NodeManager 端口（`localhost:41471` 一类）每次启动都会变；计数器里的字节数、记录数、词频输出是确定的。
- 运行时间受机器影响：本次 `wordcount` 约 34 秒，Streaming 作业约 2 分 24 秒（Rosetta 转译）。
- 失败路径的 `EXIT=255` 来自 `hadoop jar`；不同 Hadoop 小版本报错文字可能略有差异，异常类名一致。
- 镜像较大（约 3GB 磁盘），验证完可执行 `docker rmi apache/hadoop:3.4.1` 释放空间；容器由 `scripts/run.sh` 的退出钩子自动删除。
# 61.0-spark-basics：这一节所有命令的可跑环境

[61.0 Spark 上手：第一个作业](../../../v2/L4-组件与技术/61-大数据处理/61.0-Spark上手.md) 的两层演示。

## 环境（2026-12-12 远程实测）

- 服务器：Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic），x86_64，1 核 / 1.9G 内存
- Docker 29.10.2，镜像 `apache/spark:3.5.10-python3`（钉死版本）
  - 镜像内：Spark 3.5.10 / Java（OpenJDK 11.0.33）/ Scala 2.12.18 / Python 3.10.12
- 集群形态：standalone，1 master + 1 worker（worker 限 900m / 1 core，避免小机器 OOM）
- 端口只绑回环：8080（master UI）、8081（worker UI）；7077 是作业提交口
- 原理版：Go 1.27.1（标准库，零依赖），macOS 本机 `go run` 通过

## 为什么用 Python 写 Spark 作业（不是 Go）

Spark 的官方 API 是 Scala / Java / Python / R，**没有 Go API**。按全书「Go 优先、宿主语言例外」的约定，这里用 PySpark（Spark 自带的 Python 接口）；Go 只用来写原理版，把 map → shuffle → reduce 的骨架手写一遍。

## 目录

| 文件 | 是什么 |
|---|---|
| `run.sh` | 一键起集群并跑完全部操作（装 → 起 → 连 → 验 1–2 → 失败 1–3） |
| `teardown.sh` | 退场：删容器与网络，确认端口释放 |
| `app/wordcount.py` | 生产版作业：RDD 经典 WordCount（flatMap→map→reduceByKey） |
| `app/dataframe.py` | 生产版作业：DataFrame + Spark SQL 分组聚合 |
| `data/words.txt` | 4 行输入，共 12 个词，手算可得 hello=4 / spark=5 / 其余各 1 |
| `principle/main.go` | 原理版：Go 标准库手写 map→shuffle→reduce，与生产版同一份数据 |
| `principle-raw.txt` | 原理版真实输出 |
| `raw.txt` | 生产版全部真实回显（含三条失败路径原文） |
| `logs/` | 远端 scp 回来的原始日志（未改写），raw.txt 由它摘录 |

## 原理版怎么跑

```bash
cd principle && go run main.go ../data/words.txt
```

不需要容器、不需要 Java、不需要网络。改 `data/words.txt` 重跑，输出格式不变。

## 生产版怎么跑

```bash
./run.sh        # 装 + 起 + 连 + 验 + 三条失败路径，约 90 秒
./teardown.sh   # 退
```

前置：Docker 可用，7077 / 8080 / 8081 空闲，可用内存 ≥ 1.5G。`run.sh` 只操作名为 `spark-master` / `spark-worker` 的容器和 `spark-net` 网络，不会碰别的容器。

## 笔记（踩过的，别再踩）

- **提交要在 `spark-net` 网络内的容器里发**：从宿主机或临时容器用 `--network spark-net` 提交时，`spark-master` 这个名字偶发解析不到（`UnknownHostException: spark-master`），作业卡在等 executor。最稳的做法是在 master 容器里 `docker exec ... spark-submit`，它自己的 `--network-alias spark-master` 一定解析得到。原理版用 `--master local[1]` 则完全不依赖集群和网络。
- **两个容器都要挂同一份 `/work`**：只在提交容器挂数据卷，executor 所在的 worker 看不到 `/work/data/words.txt`，会报 `Input path does not exist`。用 `-v "$PWD:/work"` 同时挂到 master 和 worker。
- **Spark 3.5 有 driver 内存下限**：`--driver-memory 256m` 直接报 `INVALID_DRIVER_MEMORY: System memory ... must be at least 471859200`（约 450MiB），作业根本不会初始化。最小值给 512m。
- **别在 1.9G 的机器上申请 `--executor-memory 2g`**：申请远超 worker 拥有的内存时，driver 被内核 OOM killer 杀掉（退出码 137），连日志都没有；worker 只剩 900m，实际给 512m 就够跑这个作业。
- **WordCount 和 DataFrame 结果必须一致**：两份作业读同一份 `words.txt`，都得到 hello=4 / spark=5 / fast=is=world=1，总和 12；这是核对「两种 API 同一份数据」的判据。
- **URL 里的 `spark://` 不是网址**：它是 Spark standalone 集群的地址格式，`spark-master:7077` 是 master 容器名 + 提交端口；浏览器看状态用 http 的 8080，两者别混。
- **WordCount 四行手算**：`hello spark hello` / `spark is fast` / `hello world hello` / `spark spark spark` → hello 4、spark 5、is 1、fast 1、world 1，共 12 词。
- **镜像 `python3` tag 自带 Java**：不用在宿主机装 JDK；`spark-submit --version` 回显里能看到 OpenJDK 11 和 Scala 2.12 版本，版本写进正文便于复现。

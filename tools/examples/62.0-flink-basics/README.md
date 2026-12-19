# 62.0-flink-basics：这一节所有命令的可跑环境

[62.0 Flink 上手：DataStream 与 checkpoint](../../../v2/L4-组件与技术/62-实时计算与流处理/62.0-Flink上手.md) 的两层演示。

## 环境（2026-12-12 远程实测；2026-12-18 本地 Docker 复验）

- 服务器：Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic），x86_64，1 核 / 1.9G 内存
- Docker 29.10.2
- 基础镜像 `flink:1.20.6-scala_2.12-java11`（Flink 1.20.6 / OpenJDK 11.0.33 / Scala 2.12），钉死版本
- 派生镜像 `flink-py:1.20.6`：基础镜像 + `openjdk-11-jdk-headless`（要 `javac` 编作业）+ `python3`（跑造数脚本）+ `/ckp` 属主给 flink
- 集群形态：standalone session 集群，1 JobManager（704m 进程内存）+ 1 TaskManager（1024m 进程内存，1 slot，托管内存关）
- checkpoint / savepoint 落在命名卷 `flink-ckp` 的 `/ckp` 下，两个容器共享
- 端口只绑回环：`127.0.0.1:8081`（Web UI + REST）；6123 不映射
- 原理版：Go 1.27.1（标准库，零依赖），macOS 本机 `go build` 通过
- 2026-12-18 复验：本地 macOS arm64 / Docker Desktop（8 核 / 4G）用同一脚本跑通：`checkpoints` 回显 `completed: 4, failed: 0`，`chk-4/_metadata` 5843 B，恢复日志 `dataBytes=3910`，savepoint 恢复与三条失败路径原文一致（JobID、计数、checkpoint 编号随运行变化）

## 为什么作业用 Java 而不是 Go

Flink **没有 Go API**，官方接口只有 Java/Scala、Python（PyFlink）、SQL 四套。按全书「Go 优先、宿主语言例外」的约定，这里用 Flink 的主语言 Java：作业 53 行（含注释），正文逐行解释；Go 只用来写原理版（135 行，含注释），把「状态 + 位点一起存档」的骨架手写一遍。

试过 PyFlink（Python 那套），没采用：官方镜像不带 Python，要自己装 `apache-flink` 一整包依赖（镜像大一圈），每个 TaskManager 还要额外起一个 Python worker；这台 1 核 1.9G 的机器上它把 TaskManager 拖到心跳超时。Java 作业的运行时开销小得多，也更接近生产写法。

## 目录

| 文件 | 是什么 |
|---|---|
| `run.sh` | 一键跑完：装 → 起 → 连 → 验 1–4 → 三条失败路径（约 5 分钟） |
| `teardown.sh` | 退场：删容器、网络、卷，确认端口释放 |
| `Dockerfile` | 派生镜像：补 JDK + python3，并把 `/ckp` 属主给 flink |
| `app/CounterJob.java` | 生产版作业：socket 源 → keyBy → ValueState 计数 → print |
| `app/feeder.py` | 造数脚本：TCP 服务，每 0.2 秒写一个词（四个词轮流） |
| `principle/main.go` + `go.mod` | 原理版：Go 手写「状态 + 位点」快照与恢复，含崩溃与无快照对照 |
| `principle-raw.txt` | 原理版四段真实输出 |
| `data/words.txt` | 24 行输入（四个词各 6 次），原理版读它 |
| `raw.txt` | 生产版一次完整跑的真实回显（五步 + 三条失败路径原文）；正文引用的是 `logs/raw-all.log` 里同脚本另一次运行（JobID、计数、checkpoint 编号每次都会变） |
| `logs/` | 远端拉回来的原始日志，`raw.txt` 由它摘录 |

## 原理版怎么跑

```bash
cd principle && go build -o checkpoint-demo . && ./checkpoint-demo ../data/words.txt
```

不需要容器、不需要 Java、不需要网络。按正文顺序跑：

```bash
./checkpoint-demo ../data/words.txt                 # 一路跑完，看快照点
cat snapshot.json                                   # 快照里只有 offset + counts
rm -f snapshot.json && ./checkpoint-demo --crash-at 15 ../data/words.txt   # 崩在第 15 条
./checkpoint-demo --resume ../data/words.txt         # 从 offset=10 接着算
rm -f snapshot.json && ./checkpoint-demo --crash-at 15 --no-checkpoint ../data/words.txt
./checkpoint-demo --resume ../data/words.txt         # 对照：没有快照只能从头
```

## 生产版怎么跑

```bash
./run.sh          # 装 + 起 + 连 + 验 1–4 + 三条失败路径，约 5 分钟
./teardown.sh     # 退
```

前置：Docker 可用，8081 / 6123 空闲，可用内存 ≥ 1.5G。`run.sh` 只操作 `flink-*` 的容器、`flink-net` 网络和 `flink-ckp` 卷，不动别的容器。

## 笔记（踩过的，别再踩）

1. **官方镜像只有 JRE**：`javac` / `python3` 都没有，作业要先在派生镜像里装 JDK 才能编。
2. **入口脚本降权**：服务进程跑在 uid 9999（flink），命名卷挂上来是 root 所有 → `Failed to create directory for shared state`。派生镜像里 `mkdir /ckp && chown flink:flink /ckp` 解决。
3. **checkpoint 目录必须共享**：两个容器各写自己的 `/tmp` 时，单机能跑、恢复时 JobManager 找不到 TaskManager 写的文件。
4. **内存模型不是堆**：`process.size: 704m` 只留下 128m 堆（减去 JVM 开销 192m、元空间 256m、堆外 128m）；给 512m 的 TaskManager 会被启动校验直接拒。
5. **默认只留 1 份 checkpoint**：`ls` 时只看得到最新的 `chk-N`，旧的写成功就删；要留多份调 `state.checkpoints.num-retained`。
6. **`flink stop` 在 socket 源上不稳**：会卡在 `SocketTextStreamFunction.run` 的读循环里，改用 `flink savepoint` + `flink cancel` 两步。
7. **这台机器慢**：1 核 1.9G，JobManager 的 REST 要 40–70 秒才就绪，TaskManager 注册再等十几秒；脚本里的 `sleep` 不是保险，等 `overview` 里 `taskmanagers:1` 出现才是。

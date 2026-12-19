# 62.2 窗口与水位线 示例

对应正文：[62.2 窗口与水位线](../../../v2/L4-组件与技术/62-实时计算与流处理/62.2-窗口与水位线.md)

本目录放两层演示的全部代码与真实输出：

- `principle/main.go`：原理版（只依赖 Go 标准库）。12 条事件、10 秒滚动窗口，把水位延迟 `delay` 取 0 / 5 / 20 秒各跑一遍，并演示滑动窗口与会话窗口。
- `production/SqlRunner.java`：把一个 `.sql` 文件拆成多条语句交给 Flink Table API 执行并打印结果的小工具。
- `production/LatenessJob.java`：DataStream 版失败路径演示——水位延迟 0，`allowedLateness` 取 0 秒 / 5 秒，迟到数据走 side output。
- `production/sql/`：5 个 SQL 文件（三种窗口各一份，外加「水位延迟 0」和「会话漏写 PARTITION BY」两个失败样例）。
- `production/events.csv`：与原理版完全相同的 12 条事件。
- `Dockerfile`：在 `flink:1.20.6-scala_2.12-java11` 上补 JDK 11，供容器内 `javac` 编译。
- `run.sh` / `teardown.sh`：复现与清场。
- `raw.txt`：最近一次 `run.sh` 的完整原始输出。

## 跑法

前置：本机 Docker 可用（实测 Docker Engine 29.9.2，macOS arm64 / linux-arm64 镜像；若在 x86_64 机器上跑，Docker 会拉对应的 amd64 镜像）。

```bash
cd tools/examples/62.2-window-watermark
./run.sh        # 构建镜像 → 起 Flink 1.20.6 会话集群 → 编译 → 跑 5 条 SQL + 2 次 DataStream 作业
./teardown.sh   # 删掉 luban622-* 容器和 luban622-net 网络，确认 8081 释放
```

只想跑原理版（不需要 Flink）：

```bash
cd tools/examples/62.2-window-watermark
go run principle/main.go
# 或者用 Docker 里的 Go：
docker run --rm -v "$PWD/principle:/w" -w /w -e GO111MODULE=off golang:1.27.1-bookworm go run main.go
```

## 实测环境

- 原理版：Go 1.27.1（`golang:1.27.1-bookworm` 容器内 `go run main.go`，linux/arm64）。
- 生产版：Flink 1.20.6（`flink:1.20.6-scala_2.12-java11`），Docker Engine 29.9.2（macOS arm64 Docker Desktop）。
- 说明：原始计划优先在远程 Ubuntu 服务器（1 核 2G）的 Docker 里跑，当时该机被其他任务占满（load 24–43，JobManager 启动的 Pekko 超时），三次启动失败后回退到本机 Docker 完成验证；运行脚本与镜像版本与远程一致，不依赖本机路径。

## 真实输出（关键部分）

`raw.txt` 是 `run.sh` 的完整输出，正文引用的关键行如下。

原理版：

```text
delay    counts(0,10,20,30) dropped    max-emit-delay
0        2,4,2,2            2          5s
5        3,4,2,2            1          14s
20       4,4,2,2            0          24s
```

Flink SQL（`WATERMARK ... INTERVAL '20' SECOND`）：

```text
01_tumble.sql  → [0,10)=4, [10,20)=4, [20,30)=2, [30,40)=2
02_hop.sql     → 4, 4, 4, 3, 2, 1, 2, 1（WHERE window_start >= 数据起点，过滤掉 HOP 按纪元对齐切出的跨零点窗口）
03_session.sql → A: [2,26) 7 条、[33,38) 1 条；B: [3,8)、[12,17)、[22,27)、[35,40) 各 1 条
```

失败路径一（水位延迟 0，`fail_watermark_0.sql`）：`[0,10)` 从 4 条变成 2 条，丢了 B3 和 A9（与 Go 原理版 `delay=0` 的 2、4、2、2 和丢弃 2 条一致）。

失败路径二（`LatenessJob`，水位延迟 0）：

```text
allowedLateness=0s: [0,10) count=2 ids=[A2,A4]; LATE B3; [10,20) count=4; LATE A9
allowedLateness=5s: [0,10) count=2 → count=3 ids=[A2,A4,B3]; LATE A9
```

失败路径三（会话漏写 `PARTITION BY (user_id)`，`fail_session_no_partition.sql`）：`[00:00:02, 00:00:27)` 一个窗口里同时出现 A、B 两个用户，最后稳定值 A 7 条、B 3 条（正确结果是 A `[2,26)` 7 条、B 四段各 1 条）。

## 哪些数字可能漂

- 容器启动、作业提交耗时与 JobID 每次会变；窗口计数和输出行不会变（输入文件固定）。
- `LatenessJob` 的 `WIN>` / `LATE>` 两条流输出顺序在不同运行间可能交错（它们来自不同的输出算子），但每个窗口的条数、`watermark=` 值、旁路事件集合不变。
- `fail_session_no_partition.sql` 的流式输出在 Flink 里是增量更新（中间会出现 `UPDATE_BEFORE` / `UPDATE_AFTER`），`SqlRunner` 默认按收到的每一行打印；`raw.txt` 里保留的是这种原始形式。正文引用的是最后稳定值：A 7 条、B 3 条。
- `03_session.sql`（带 `PARTITION BY (user_id)`）实测只输出最终会话的 `INSERT` 行，没有中间更新行。
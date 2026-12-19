# 62.1 流处理模型与时间语义：可运行示例

本目录对应 `v2/L4-组件与技术/62-实时计算与流处理/62.1-流处理模型与时间语义.md`。原理版用 Go 手算同一批 10 条事件在三种口径下的结果；生产版用 Flink 1.20.6 SQL 对同一批事件跑出与原理版一致的数字，并保留三条真实失败路径。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/main.go`、`go.mod` | 37 行 Go 原理版：处理时间 / 事件时间 + 30 秒水位 / 事件时间 + 300 秒水位，含迟到丢弃计数 |
| `data/events-30/events.csv` | 与原理版同源的 10 条事件，按到达顺序排列，末尾追加一条推进水位用的 `e_end`（10:11:00） |
| `data/events-noend/events.csv` | 只有前 10 条，用来复现「水位停滞、最后两个窗口不出结果」 |
| `sql/job-et30.sql` | 事件时间 + 30 秒水位延迟（`WATERMARK FOR ts AS ts - INTERVAL '30' SECOND`） |
| `sql/job-et300.sql` | 同一输入，水位延迟改成 5 分钟（`INTERVAL '5' MINUTE`；写成 `'300' SECOND` 会触发精度报错） |
| `sql/job-bad.sql` | 建表漏写 WATERMARK，复现校验报错 |
| `sql/job-noend.sql` | 用 `events-noend` 输入，复现水位停在 10:03:40、后两个窗口不输出 |
| `logs/remote/` | 本轮远程实测的原始回显：`principle-raw.txt`、`et30-print.txt`、`et300-print.txt`、`noend-print.txt`、`bad-error.txt`、`interval-error.txt`、`taskmanager.log` |

## 实测环境

- 远程 Ubuntu 24.04.1 LTS x86_64，1 核，1.9 GiB 内存（4 GiB swap），Docker 29.10.2
- Go 镜像 `golang:1.27.1-bookworm`（`go1.27.1 linux/amd64`）
- Flink 镜像 `flink:1.20.6-scala_2.12-java11`，JobManager `704m` + TaskManager `1200m`（`taskmanager.memory.managed.size=128m`，窗口算子需要托管内存；设成 0 会报 `NullPointerException: Initial Segment may not be null`）
- SQL 用 `sql-client.sh embedded -f /sql/job-*.sql` 提交到同容器内的会话集群，结果从 TaskManager 日志采集（`print` sink 输出 `+I[...]` 行）

## 跑法

### 原理版

```bash
cd principle
go vet ./... && go build -o /tmp/streamtime-demo . && /tmp/streamtime-demo
```

或远程 Docker：

```bash
docker run --rm -v "$PWD/principle":/app -w /app golang:1.27.1-bookworm \
  sh -c 'go version; gofmt -l .; go vet ./... && go build -o demo . && ./demo'
```

实测输出（`logs/remote/principle-raw.txt`）：

```text
go version go1.27.1 linux/amd64
gofmt=
window true proc et30 et300
10:00     5    2    3    5
10:01     2    2    1    2
10:02     1    2    1    1
10:03     1    2    1    1
10:04     1    2    1    1
dropped: et30=3 et300=0
```

### 生产版（Flink 1.20.6 会话集群）

```bash
docker network create luban621-net
docker run -d --name luban621-jm --network luban621-net --network-alias luban621-jm \
  -v "$PWD/data":/data -v "$PWD/sql":/sql \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: luban621-jm
jobmanager.memory.process.size: 704m
parallelism.default: 1" \
  flink:1.20.6-scala_2.12-java11 jobmanager
docker run -d --name luban621-tm --network luban621-net --network-alias luban621-tm \
  -v "$PWD/data":/data \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: luban621-jm
taskmanager.memory.process.size: 1200m
taskmanager.memory.managed.size: 128m
taskmanager.memory.task.heap.size: 256m
taskmanager.numberOfTaskSlots: 4" \
  flink:1.20.6-scala_2.12-java11 taskmanager
# 等 TaskManager 注册后逐个提交（流作业不会自己结束，采集完用 REST 或 kill 掉 sql-client）
docker exec luban621-jm bin/sql-client.sh embedded -f /sql/job-et30.sql
docker logs luban621-tm 2>&1 | grep -E '^\+I\['
```

实测输出（同一组 10 条事件 + `e_end` 推进行）：

```text
# job-et30.sql（水位延迟 30 秒）——5 个窗口共 3+1+1+1+1=7 条，3 条迟到被丢弃
+I[2026-01-01T10:00, 2026-01-01T10:01, 3]
+I[2026-01-01T10:01, 2026-01-01T10:02, 1]
+I[2026-01-01T10:02, 2026-01-01T10:03, 1]
+I[2026-01-01T10:03, 2026-01-01T10:04, 1]
+I[2026-01-01T10:04, 2026-01-01T10:05, 1]

# job-et300.sql（水位延迟 5 分钟）——5 个窗口共 5+2+1+1+1=10 条，无丢弃
+I[2026-01-01T10:00, 2026-01-01T10:01, 5]
+I[2026-01-01T10:01, 2026-01-01T10:02, 2]
+I[2026-01-01T10:02, 2026-01-01T10:03, 1]
+I[2026-01-01T10:03, 2026-01-01T10:04, 1]
+I[2026-01-01T10:04, 2026-01-01T10:05, 1]
```

失败路径回显：

```text
# job-bad.sql：漏写 WATERMARK
org.apache.flink.table.api.ValidationException: The window function requires the timecol is a time attribute type, but is TIMESTAMP(3).

# job-noend.sql：水位停在 10:03:40，只输出 3 个窗口
+I[2026-01-01T10:00, 2026-01-01T10:01, 3]
+I[2026-01-01T10:01, 2026-01-01T10:02, 1]
+I[2026-01-01T10:02, 2026-01-01T10:03, 1]

# 把 30 秒直接改成 300 秒：Calcite 校验报间隔精度
org.apache.calcite.sql.validate.SqlValidatorException: Interval field value 300 exceeds precision of SECOND(2) field
```

## 清理

验证后已删除远程本轮创建的两个容器（`luban621-jm`、`luban621-tm`）、网络 `luban621-net`、临时目录 `/tmp/luban621` 以及本轮拉取的 `flink:1.20.6-scala_2.12-java11` 镜像；未删远程既有内容。
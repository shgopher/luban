# 62.4 Exactly-once 语义 · 示例区

对应书稿：[62.4 Exactly-once 语义](../../../v2/L4-组件与技术/62-实时计算与流处理/62.4-Exactly-once语义.md)

本目录有两层演示：

- `principle/main.go`：纯 Go 标准库的 20 条事件模拟，演示 at-least-once、2PC 的三种崩溃点，以及「commit 早于 checkpoint 完成」这一种错误顺序。
- `prod/`：Flink 1.18.1 + Kafka 3.7.0 的真实链路，4 个 Flink SQL 作业、1 个 Dockerfile 和实跑脚本；raw 证据在 `raw/`。

## 环境说明

- 原理版：远程 Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / `golang:1.27.1-bookworm`（Go 1.27.1）实跑；本机 Docker 同镜像复跑结果逐字一致。
- 生产版：优先尝试远程 Docker，但远程为 1 vCPU / 1968MB，验证时 `free -m` 可用仅 468MB、load average 15.82，且已运行 `luban621-jm/tm`、`luban623-jm/tm` 两套 Flink 集群（见 `raw/02-remote-env.txt`），资源不足以再起 Kafka + Flink 1.18.1（会挤掉别的任务），因此回退本机 Docker 29.9.2（macOS arm64，8 CPU / 3.8 GiB）实跑。镜像：`apache/kafka:3.7.0`、`flink:1.18.1-scala_2.12-java11`，连接器 `flink-sql-connector-kafka-3.0.2-1.18.jar`（见 `raw/01-env-local.txt`）。

## 原理版跑法

```bash
cd principle
GO111MODULE=off go run main.go
```

或 Docker（不依赖本机 Go）：

```bash
docker run --rm -v "$PWD/principle:/src" -w /src golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && go vet ./... && go run .'
```

真实输出（`raw/00-principle-remote.txt`）：

```text
=== 20 条 +1 事件，每 5 条一个 checkpoint ===
scenario                             sink   expect  dup  lost
at-least-once crash@7                22     20      2    0
2PC crash before CP done             20     20      0    0
2PC crash after CP, before commit    20     20      0    0
2PC crash after commit               20     20      0    0
2PC commit before CP done            25     20      5    0
恢复规则：1) 按 checkpoint 里的 tx 补提交（幂等）2) 未进 checkpoint 的 staged 丢弃 3) 从位点后重放
```

## 生产版跑法

实跑脚本保留了 `/tmp/luban624` 作为工作目录（脚本里的路径按此写死），按下面步骤可复现：

```bash
mkdir -p /tmp/luban624/sql /tmp/luban624/checkpoints
cp prod/*.sql /tmp/luban624/sql/
cp prod/Dockerfile.flink /tmp/luban624/
curl -fSL -o /tmp/luban624/flink-sql-connector-kafka-3.0.2-1.18.jar \
  https://repo1.maven.org/maven2/org/apache/flink/flink-sql-connector-kafka/3.0.2-1.18/flink-sql-connector-kafka-3.0.2-1.18.jar
docker build -f /tmp/luban624/Dockerfile.flink -t luban624-flink:1.18.1 /tmp/luban624

cp prod/start-env.sh prod/exp-a2.sh prod/exp-b.sh prod/exp-c.sh /tmp/luban624/
bash /tmp/luban624/start-env.sh   # 起 kafka + flink jm/tm，建 8 个 topic，Flink REST 在 localhost:18081
bash /tmp/luban624/exp-a2.sh      # 正常 exactly-once：400 条 + 可见性采样 + checkpoint/事务计数
bash /tmp/luban624/exp-b.sh       # exactly-once 恢复：第 8s kill TM，2s 后拉起，再等 24s
bash /tmp/luban624/exp-c.sh       # 同操作 at-least-once：输出 420 条 / 去重 400
```

失败路径 C（事务超时不改默认值）单独提交：

```bash
docker run --rm --network luban624-net -v /tmp/luban624/sql:/sql:ro \
  -e JAVA_TOOL_OPTIONS="-Xmx384m" luban624-flink:1.18.1 \
  /opt/flink/bin/sql-client.sh -f /sql/03-job-badtimeout.sql
docker logs luban624-jm 2>&1 | grep -E 'eo-kafka-sink-badtimeout.*switched from state'
docker logs luban624-tm 2>&1 | grep 'transaction timeout is larger'
```

> 说明：`start-env.sh` 与三个 `exp-*.sh` 按实跑整理；`start-env.sh` 的 topic 列表补上了实跑时手工建过的 `eo-src-badtimeout`。其余命令与参数未改。

## 真实输出与波动说明

| 文件 | 内容 |
|---|---|
| `raw/00-principle-remote.txt` | 远程 Go 程序真实输出 |
| `raw/01-env-local.txt` | 本机 Docker / 镜像 / Flink 1.18.1 / Kafka 3.7.0 版本 |
| `raw/02-remote-env.txt` | 远程资源不足的证据（1 核、可用 468MB、load 15.82、已有两套 Flink） |
| `raw/03-eo-normal.txt` | 正常 exactly-once：400 条 → read_committed 400 / distinct 400；可见性采样 t=1..7；checkpoint `completed=18, failed=1, total=19`；事务 11 CompleteCommit + 9 Empty |
| `raw/04-eo-recovery.txt` | kill TM 后恢复：final 400/400；checkpoint `restored=1, completed=29, failed=9`；事务 4 CompleteCommit + 36 Empty；JM 日志 `Restoring job ... from Checkpoint 7` |
| `raw/05-atleast-once.txt` | 降级 at-least-once 后 kill TM：`total_records=420 distinct_ids=400 duplicates=20`，重复 id 为 122–141；下游 `sort -n \| uniq \| wc -l` = 400 |
| `raw/06-bad-timeout.txt` | broker `transaction.max.timeout.ms=900000`；TM 真实异常 `Unexpected error in InitProducerIdResponse; The transaction timeout is larger...`；作业 RUNNING→RESTARTING 循环 |
| `raw/07-cleanup-local.txt` | 本地容器 / 网络 / 自建镜像清理与残留检查 |
| `raw/08-cleanup-remote.txt` | 远程 `/root/luban624-20261218` 清理，`DIR_GONE` |

会漂的数：

- checkpoint 的 `total`、`completed`、`failed` 随 producer 速度和 kill 时刻变化；`failed=1` 是启动瞬间 checkpoints 响应里 `"Not all required tasks are currently running"` 的一次记录，不影响 completed 的 checkpoint。
- 重复 id 的区间取决于 kill TM 时消费到哪一条；本节实测是 122–141 共 20 条，只要 `duplicates = 20` 量级与「重复条数 = 重放区间长度」的规律不变即可。
- Kafka 事务 ID 形如 `flink-eo-test-0-<checkpointId>`、`flink-eo-recover-0-<n>`，每次运行的编号不同。
- 时间戳、JID 每次不同。

## 清理

本地（容器即用即删，并删掉临时网络与自建镜像）：

```bash
docker rm -f luban624-kafka luban624-jm luban624-tm
docker network rm luban624-net
docker rmi luban624-flink:1.18.1
rm -rf /tmp/luban624
```

远程只删本节创建的 `/root/luban624-20261218`，不动服务器上既有的 `luban621-*`、`luban623-*` 容器与镜像；清理回显见 `raw/08-cleanup-remote.txt`。
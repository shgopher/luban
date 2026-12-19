# 62.6-realtime-warehouse：实时数仓的原理版与生产版

对应节：[62.6 实时数仓：迟到数据、重复投递、对账回刷](../../../v2/L4-组件与技术/62-实时计算与流处理/62.6-实时数仓.md)。

两件交付物：

- **原理版** `principle/main.go`：纯 Go 标准库（Go 1.27.1、`GO111MODULE=off`），用 9 条订单事件模拟「事件时间 1 分钟窗口 + 水位线关窗 + 按业务主键/版本去重 + 迟到退款 upsert + 离线批处理对账」，并输出 append-only 反例（8 行 / gross 1120 / net 920）与正确结果（7 窗口 / gross 920 / net 720）。
- **生产版** `prod/01_schema.sql` ~ `prod/07_rollback.sql`：ClickHouse 24.8（24.8.14.39）上的 ODS（MergeTree）→ DWD（ReplacingMergeTree(version)）→ ADS（ReplacingMergeTree(version)）三层，同一组 9 条事件分两轮写入；含真实失败路径（直接 SUM 不去重得到 1120；主键漏 `region` 只剩 5 行、gross 770 / net 570）与可退路径（备份表 + `EXCHANGE TABLES` 原子换回）。

## 验证环境

- 远程 Ubuntu 24.04.1 LTS（`Linux 6.8.0-48-generic x86_64`）+ Docker 29.10.2（用户提供的 `189.24.91.75`，1 核 1968 MB，验证时宿主机 load average 27–32）。
- 原理版镜像：`golang:1.27.1-bookworm`（Go 1.27.1，`go version go1.27.1 linux/amd64`）。
- 生产版镜像：`clickhouse/clickhouse-server:24.8`（`SELECT version()` 返回 `24.8.14.39`）。
- 远程只创建了容器 `luban626-ch` 与目录 `/root/luban626-20261218`，验证后已清理，未删远程既有容器与文件。

## 原理版跑法

```bash
cd principle
docker run --rm --name luban626-go --network none \
  -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

真实输出见 [`raw/00-principle-remote.txt`](raw/00-principle-remote.txt)（`gofmt -l .` 无输出、`go vet` 通过）。关键结果：

```text
批处理重算：7 个窗口，与实时 OLAP 差异 0 个；实时总 gross=920 net=720
append-only 反例：写入 8 行，按行求和 gross=1120 net=920（重复计算旧版本）
去重：跳过 1 条重复投递；若不跳过，gross 还会多 100
迟到修正：o2 的事件时间是 15s，但直到 150s 才到；[0,60) west 的版本从 v1 升到 v2。
```

9 条事件与手算步骤见正文「原理版」一节：到达 6 条（132s）时水位 100s 关闭 `[0,60)`；150s 的 `o2` 退款 v2 事件时间 15s，仍被接受并 upsert 成 v2（net 0）；最终 7 窗口 gross 920 / net 720。

## 生产版跑法

```bash
# 1) 远程起 ClickHouse 24.8（只用 1200 MB 内存上限）
docker run -d --name luban626-ch --memory 1200m --memory-swap 1800m \
  --ulimit nofile=262144:262144 clickhouse/clickhouse-server:24.8
docker exec luban626-ch clickhouse-client --query 'SELECT version()'   # 24.8.14.39

# 2) 把 prod/*.sql、prod/run-remote.sh 放到 /root/luban626-20261218，然后执行
cd /root/luban626-20261218 && bash run-remote.sh
```

`run-remote.sh` 按顺序执行 9 个 SQL 文件（每个都 `clickhouse-client --multiquery --format PrettyCompact`）：

| 文件 | 做什么 | 关键真实输出（见 [`raw/01-prod-remote.txt`](raw/01-prod-remote.txt)） |
|---|---|---|
| `01_schema.sql` | 建库 `luban626`、ODS / 维表 / DWD / ADS 四张表 | `ods_orders` MergeTree、`dwd_orders` 与 `gmv_1m` ReplacingMergeTree(version) |
| `02_round1.sql` | 前 6 条到达事件写入 ODS → DWD → ADS | ODS 6 行、DWD FINAL 5 行、ADS 5 行 |
| `02b_counts_round1.sql` | 第一轮写入后的行数 | ODS 6 行、`DWD FINAL` 5 行、ADS 5 行 |
| `03_round2_late.sql` | 3 条新事件（含 `o2` 迟到退款 v2）+ 只写回变了的窗口 | ODS 9 行、DWD FINAL 7 行、ADS 8 行（`[0,60) west` 有 v1、v2 两行） |
| `03b_counts_round2.sql` | 第二轮写入后的行数 | ODS 9 行、`DWD FINAL` 7 行、ADS 8 行 |
| `04_checks.sql` | A 直接 SUM；B `argMax` 去重；C 明细；D `OPTIMIZE FINAL` | A：8 行 gross 1120 / refund 200 / net 920；B：7 窗口 gross 920 / refund 200 / net 720；D：合并后 7 行 920 / 200 / 720 |
| `05_reconcile.sql` | 从 ODS 原始事件批处理重算并与实时逐窗口对比 | 批处理 7 窗口 920 / 200 / 720；逐窗口差异 0 行；`diff_windows = 0` |
| `06_fail_missing_dim.sql` | 失败路径 B：`ORDER BY window_start` 漏 `region` | 合并后 5 行、gross 770、net 570；`[0,60)` 与 `[60,120)` 的 east 行丢失 |
| `07_rollback.sql` | 备份 → 坏回刷（net 9999）→ `EXCHANGE TABLES` 换回 | 720 → 10719 → 720 |

与原理版对拍：8 行 / 1120 / 920 与 7 窗口 / 920 / 720 两组数字在原理版与生产版逐项一致。

## 参数与可复跑

- 原理版：事件表 `events`（9 条）、`watermarkDelay = 30`、区域映射 `regionOf` 都在 `principle/main.go` 顶部；改事件或水位延迟即可复算。
- 生产版：窗口起点为 `toDateTime('2026-11-19 00:00:00') + toIntervalSecond(intDiv(event_time, 60) * 60)`，与原理版的 `0s/60s/120s/180s/240s` 窗口一一对应；`01_schema.sql` 首行 `DROP DATABASE IF EXISTS luban626` 可重复执行。
- 说明：ClickHouse 的 `ReplacingMergeTree(version)` 只在后台合并时去重，写入后立即查询需 `FINAL` 或 `argMax(列, version)`；因此正文把「直接 SUM」列为第一条失败路径。`03_round2_late.sql` 里 `INSERT INTO gmv_1m ... SELECT ... FROM gmv_1m` 的自引用读取在 ClickHouse 24.8 单机实测可正常执行（读的是插入前的快照）。
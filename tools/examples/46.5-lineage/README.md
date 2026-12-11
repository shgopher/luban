# 46.5 数据治理与血缘 · 示例包

对应正文：[46.5 数据治理与血缘](../../../v2/L4-组件与技术/46-数据架构/46.5-数据治理与血缘.md)

三个部分，各自独立跑：

| 目录 | 是什么 | 依赖 |
|---|---|---|
| `go/` | 原理版：硬编码的两张图（表级 + 列级），BFS 算下游、追源、算列级影响面 | 只要 Go 1.21+ |
| `parse/` | 生产版一：用 sqlglot 把 `sql/` 里的真实 SQL 拆成列级边，落 `parse/edges.json` | Python 3.11+ / `sqlglot==27.20.0` |
| `marquez/` | 生产版二：Docker 起 Marquez（OpenLineage），发事件、查影响面、演示两条失败路径 | Docker + Go 1.21+ |

## 原理版

```bash
cd go
go run ./cmd/impact    # 表级：改 ods.ods_orders / dws.dws_sales 的下游与最终消费方
go run ./cmd/column    # 列级：两个同名 gmv 各自追源；改 refund_amount 的列级影响面
```

两张图完全硬编码，不连任何组件，输出每次一样，可以和正文的读数表逐行对。

关键结果（本机 Go 1.27.1 / darwin arm64）：

```text
改 ods.ods_orders：10 个下游、4 个最终消费方
  1 跳：[dwd.dwd_orders]
  2 跳：[ads.ads_report ads.ads_yesterday dws.dws_sales dws.dws_user_value]
  3 跳：[ads.ads_bi_daily bi.gmv_board bi.ops_board ml.churn_feature ml.forecast_feature]

追源 ads.ads_report.gmv  → dws.dws_sales.gmv → dwd.dwd_orders.gmv → ods.ods_orders.amount
追源 ads.ads_bi_daily.gmv → dws.dws_sales.net_gmv → dwd.dwd_orders.net_amount → amount + refund_amount
改 ods.ods_orders.refund_amount 波及 5 列
```

## 生产版一：解析真实 SQL

```bash
cd parse
python3 -m venv .venv && . .venv/bin/activate
pip install -r requirements.txt
python3 lineage_sqlglot.py ../sql/0*.sql   # 8 个任务，落 edges.json
python3 lineage_sqlglot.py ../sql/bad_proc.sql  # 存储过程：解析失败
```

`sql/` 下 8 个文件就是一条完整的数仓链路（ODS → DWD → DIM → DWS → ADS），
其中 `08_ads_yesterday.sql` 故意写成 `SELECT *`，用来演示列级血缘的断链。

本机结果（sqlglot 27.20.0 / Python 3.13.12）：

```text
合计 8 个任务 / 29 条列级边 / 1 个列没拆出 / 0 个文件解析失败 -> edges.json
```

## 生产版二：写进 Marquez，再查出来

```bash
cd marquez
./run.sh all        # 起容器 → 解析 → 发事件 → 5 个查询 → 2 条失败路径 → 重置
./run.sh q1         # 单跑某一步（up/parse/emit/q1..q5/f1/f2/reset）
./run.sh down 2>/dev/null || docker compose down -v
```

端口：Marquez API `15000`、admin `15001`、Postgres `15432`。命名空间 `hive://prod`。

七个步骤各自证明一件事：

| 步骤 | 复现什么 | 关键数字（本机实测） |
|---|---|---|
| `q1` | 表级影响面 | 6 个下游数据集（不含未登记的 4 个消费方）：1 跳 `dwd_orders`；2 跳 `ads_report/ads_yesterday/dws_sales/dws_user_value`；3 跳 `ads_bi_daily` |
| `q2` | 列级追源 | `ads_report.gmv` 三跳到 `ods_orders.amount` |
| `q3` | 同名不同源 | `ads_bi_daily.gmv` 三跳到 `net_amount`，上游是 amount + refund_amount |
| `q4` | 列级影响面 | 读 10 个数据集 / 31 条边，算出改 `refund_amount` 波及 5 列 |
| `q5` | 列级断链 | `ads_yesterday` 是 `SELECT *`，列级 404 |
| `f1` | 命名空间不一致 | 下游清单里出现两份 `dws_sales`，6 → 7 |
| `f2` | 只发 START 不发 COMPLETE | `ads.ads_report` 停在 `RUNNING`，`endedAt` 比 `startedAt` 还早 |

### 为什么 29 条边、31 条源

29 是「输出列」的个数（一行 = 一个输出列，可能对应多个源列）；31 是「源列对」的个数：
`dwd_orders.net_amount` 和 `ads_report.arpu` 各有两个上游列，所以多出 2 条。

### 会漂的数

- 事件里的 `eventTime` 取发送时刻，所以 Marquez 里的 `createdAt/updatedAt` 每次不同；结论只看向下游关系，不看时间戳。
- 引擎跑在 `linux/amd64` 镜像上（Apple Silicon 走 Rosetta），冷启动约 20 秒；`docker compose up -d --wait` 会等到健康检查通过再返回。

### 环境

```text
Go 1.27.1 / darwin arm64
Python 3.13.12 / sqlglot 27.20.0
Marquez 0.49.0（marquezproject/marquez:0.49.0，amd64）
Postgres 14（postgres:14-alpine）
Docker Compose v5.6.1
```

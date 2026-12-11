# 46.8 数据集成：ETL / ELT 的三段职责 · 示例区

对应正文：[46.8 数据集成：ETL / ELT 的三段职责](../../../v2/L4-组件与技术/46-数据架构/46.8-数据集成ETL.md)

两层演示用的是**同一组订单数据**（3 行起步 → 第二轮 1003 取消、1004 新增、1005 软删除），原理版与生产版的结果可以对拍：两轮之后都是 4 行、合计 546.50 元。

## 目录

| 路径 | 是什么 |
|---|---|
| `go/` | **原理版**：Go 程序演示水位增量抽取 + 业务主键幂等 upsert，含崩溃重跑与追加写对照 |
| `dbt/` | **生产版**：dbt-core 1.12.8 + dbt-duckdb 1.11.1（DuckDB 文件库 `shop.duckdb`），staging → marts 两层模型 |
| `.cache/` | 两次真实运行的原始输出（`principle.out` / `prod.out`，未编辑） |

## 原理版跑法

```bash
cd go
go run .
```

要点：水位在**加载成功之后**才提交；「重跑」段故意把水位回退到上一轮已提交值，模拟“加载成功、水位未提交即崩溃”。

真实输出（2026-12-11，`.cache/principle.out`）：

```text
[第一轮 全量起步] 水位=0001-01-01T00:00:00Z 抽到 3 行: 1001(PAID) 1002(PAID) 1003(PENDING) | upsert表=3行 append表=3行 新水位=2026-12-01T11:30:00+08:00
[第二轮 增量] 水位=2026-12-01T11:30:00+08:00 抽到 2 行: 1003(CANCELLED) 1004(PAID) | upsert表=4行 append表=5行 新水位=2026-12-02T09:15:00+08:00
[重跑（模拟加载成功、水位未提交即崩溃）] 重跑窗口 水位=2026-12-01T11:30:00+08:00 又抽到 2 行: 1003(CANCELLED) 1004(PAID) | upsert表=4行 append表=7行
对账：upsert 合计 546.50 元 / append 合计 1165.50 元（源表实际 4 行 546.50 元）
```

注意：append 表在第二轮就已经有 5 行（1003 的 PENDING 和 CANCELLED 各一行）——追加写在**第一次重跑之前**就已经错了，重跑只是雪上加霜。

## 生产版跑法

```bash
pip3 install dbt-duckdb   # 一次性；本机版本：dbt-core 1.12.8 + dbt-duckdb 1.11.1
cd dbt
./run.sh                  # 全链路：seed → run → 增量 → 空跑 → test → 重复注入 → test FAIL → full-refresh 重建
```

`run.sh` 的场景与真实结果（2026-12-11，完整回显见 `.cache/prod.out`）：

| 场景 | 动作 | 真实结果 |
|---|---|---|
| P1 全量起步 | 3 行 seed + `dbt run` | `marts.fct_orders` 3 行（1001/1002/1003） |
| P2 增量 | seed 换成 5 行（含 1005 软删除）再 `dbt run` | fct 变 4 行；1003 更新为 CANCELLED、1004 新增；**1005 留在 ODS（`is_deleted=1`），事实表 0 行** |
| P3 幂等空跑 | 无新数据再 `dbt run` | 仍 4 行、合计 546.50 元 |
| P4 门禁 | `dbt test` | PASS=5 ERROR=0（unique / not_null / accepted_values） |
| F1 失败路径 | 重复同步 1004（金额 990.00）再跑 | `unique_stg_orders_order_id` **FAIL 1**；且重复行把 fct 里 1004 的金额覆盖成 990.00 |
| 可退 | 修源头 + `dbt run --full-refresh` | 重建后 4 行 / 546.50 元，test 全绿 |

失败路径第二条（软删除漏过滤的后果）没有做成“先错后修”的两段演示：staging 一开始就带了 `is_deleted=0` 过滤。P2 的输出直接给出了证据——ODS 里有 1005、事实表里没有；如果删掉这一行过滤，45.00 元的已删订单就会进报表，读者可以自己删掉 `stg_orders.sql` 的 `where` 子句复现。

## 会漂的数

- `run.sh` 回显里的时间戳（07:16:xx 这类）每次重跑都不同；订单的 `updated_at` 与金额是写死在脚本里的，不漂。
- dbt 版本号以 `dbt --version` 实际输出为准；dbt 1.12 起 schema.yml 里用 `data_tests:`，旧版用 `tests:`。

## 边界

- DuckDB 是单机文件库，用它替身真实云数仓（Snowflake/BigQuery/ClickHouse）；`unique_key + delete+insert` 的增量语义在各家 warehouse 的 dbt adapter 上是一致的，但执行计划与并发行为不同。
- 调度（定时触发、依赖编排、告警）不在本示例内：dbt 只负责“转换”这一段，调度由 Airflow/Dagster/cron 接管；把 `./run.sh` 的 P1–P4 挂到 cron 就是手工调度版。
- 源库抽取在示例里用 seed（CSV 原样落地）代替——真实链路里这一段是 Airbyte/Fivetran/DataX 或自写抽数程序，见正文“抽取”一节。

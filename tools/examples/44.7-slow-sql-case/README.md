# 44.7 生产版：一条慢 SQL 的 digest → EXPLAIN ANALYZE → 改写 → 回归闭环

对应正文：[44.7 SQL 与查询优化](../../../v2/L4-组件与技术/44-数据库/44.7-SQL与查询优化.md)。

## 环境与复现前置

- 远程 Ubuntu 24.04.1 / Docker 29.10.2 / `mysql:8.0.46`（容器 `luban447-mysql`，映射主机端口 `13347`）。
- 环境指纹（真实回显）：`8.0.46|100663296|REPEATABLE-READ`，即 buffer pool 96 MiB、RR 隔离。
- 本机需 Go 1.24.5 + 驱动 `github.com/go-sql-driver/mysql@v1.8.1`。
- 按项目约定，实验结束**不删除**远程容器、数据库、索引或任何实验产物。

```bash
# 建库灌数（20 万行，约 5 秒）
docker exec -i luban447-mysql mysql -uroot -p<密码> < code/setup.sql
# Go 压测：两种写法各 100 次，输出 p50/p99/max
cd code && MYSQL_DSN='root:<密码>@tcp(127.0.0.1:13347)/luban447?parseTime=true&timeout=5s' \
  TABLE=orders_noidx go run bench.go   # 改写前（无二级索引）
cd code && MYSQL_DSN='root:<密码>@tcp(127.0.0.1:13347)/luban447?parseTime=true&timeout=5s' \
  TABLE=orders              go run bench.go   # 改写后（覆盖索引）
```

`code/bench.go` 里 `ORDER BY created_at DESC, id DESC`：同一天同一秒有多行，排序键不唯一时两次 `LIMIT 20` 的 `first_id` 会漂移，加唯一键才能对拍。

## 真实回显（raw/）

| 文件 | 内容 |
|---|---|
| `01-baseline.txt` | 无索引时两个写法的 `EXPLAIN ANALYZE`：均 `Table scan on orders`，340ms / 173ms |
| `02-bench-before.txt`、`05-bench-after.txt` | 首轮压测（未加唯一排序键，仅作探索，不用于正文对拍） |
| `03-digest-before.txt` | `performance_schema.events_statements_summary_by_digest`：两条 digest 各 100 次，`rows_examined=20002000` |
| `04-index-plans.txt` | 错索引 `(status)` 无效；覆盖索引 `(created_at,status,user_id,amount)` 命中 `range` + `Backward index scan` + `Using index`；旧 SQL 加索引后仍扫 45020 行 |
| `06-bench-final-before.txt` | 无二级索引（`orders_noidx`）：`DATE` 写法 p50=281.72ms / p99=704.09ms；范围写法 p50=202.43ms / p99=529.12ms |
| `07-bench-final-after.txt` | 覆盖索引 + 范围写法：p50=3.53ms / p99=66.79ms；先 `first_id=172790` 两边一致 |
| `08-digest-after.txt` | 优化后 digest 累计：范围写法调用 100→200 次，`rows_examined` 20,002,000→20,004,000，新增 100 次只多扫 2000 行（每次 20 行） |
| `09-slowlog.txt` | 真实慢日志：`Query_time: 0.127969 Rows_examined: 200000` |

## 口径与漂移

- 压测在共享机器上跑，p99/max 会漂；正文用「量级」而非精确倍数，同机同负载下才比较毫秒数。
- `SUM_TIMER_WAIT` 单位是皮秒：`/1e9` 得毫秒，`AVG_TIMER_WAIT/1e6` 得微秒（详见 `03`、`08` 的列名）。
- `EXPLAIN` 估计的 `rows=8996` 与 `rows=5000` 实际命中不同：前者是优化器按范围估算，后者是当天真实行数；实际执行只回传 20 行。
- 「可退」的 `ALTER TABLE ... DROP INDEX ...` 命令按项目约定未在远程执行；演示用 `SET GLOBAL long_query_time=0.01` 仍保留在容器里，在自己的环境用 `SET GLOBAL long_query_time=10` 恢复即可。容器、库、索引按约定一律未清理。

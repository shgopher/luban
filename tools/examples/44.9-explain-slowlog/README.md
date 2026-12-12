# 44.9 执行计划与慢查询：从 EXPLAIN 到慢日志的完整证据链

对应正文：[44.9 查询调优：执行计划与慢日志](../../../v2/L4-组件与技术/44-数据库/44.9-执行计划与慢查询.md)。

## 环境与复现前置

- 远程 Ubuntu 24.04.1 / Docker 29.10.2 / `mysql:8.0.46`（容器 `luban449-mysql`，映射主机端口 `13349`，缓冲池 128MB，库 `luban449`）。
- 宿主机额外装了 `mysql-client-core-8.0` 提供 `mysqldumpslow`（Perl 脚本，容器内没有）。
- 本机 Go 1.27.1 跑原理版；表 `t`、`t2` 各 10 万行（递归 CTE 灌数）。
- 按项目约定：实验结束**不删除**远程容器、库、表、日志或任何实验产物。

```bash
# 1 建库灌数
docker exec -i luban449-mysql mysql -uroot -p<密码> < code/setup.sql
# 2 基础 EXPLAIN
docker exec -i luban449-mysql mysql -uroot -p<密码> --table < code/01-explain-basics.sql
# 3 计划翻转（注意 t 与 t2 的 b 分布不同，结果相反）
docker exec -i luban449-mysql mysql -uroot -p<密码> --table < code/02-plan-flip.sql
docker exec -i luban449-mysql mysql -uroot -p<密码> --table < code/03-plan-flip-empty.sql
# 4 陈旧统计（setup.sql 已把 innodb_stats_auto_recalc 设为 OFF）
docker exec -i luban449-mysql mysql -uroot -p<密码> --table < code/04-stale-clean.sql
# 5 慢日志与聚合
bash code/05-slowlog.sh && bash code/06-aggregate.sh
# 6 原理版代价模型
cd code && go run cost-model.go
# 7 digest 聚合（docker exec 必须带 -i 才能把 heredoc 喂进去）
docker exec -i luban449-mysql mysql -uroot -p<密码> --table <<'SQL'
SELECT LEFT(DIGEST_TEXT,58), COUNT_STAR, ROUND(SUM_TIMER_WAIT/1e9,1)
FROM performance_schema.events_statements_summary_by_digest
WHERE SCHEMA_NAME='luban449' ORDER BY SUM_TIMER_WAIT DESC LIMIT 10;
SQL
```

## 两层演示与原始回显

| 文件 | 对应正文 | 内容 |
|---|---|---|
| `raw/00-cost-model.txt` | 原理版 | `go run cost-model.go`：匹配行数 1→10000，代价翻转在约 2499 行；统计错 50→50000 行慢 20 倍 |
| `raw/01-explain-basics.txt` | 生产版·读计划 | `const/ref/ALL/覆盖索引` 四种 `type`；`FORMAT=TREE`；两条 `EXPLAIN ANALYZE` 的估算 vs 实际 |
| `raw/02-plan-flip.txt` | 生产版·倾斜数据 | 表 `t`：`b` 取模倾斜时，默认走 `idx_b` 只扫 2 行 0.53ms，强制 `idx_a` 扫 1000 行 1.28ms——**`FORCE INDEX` 反例** |
| `raw/03-stale-stats.txt` | 生产版·错误选择 | 表 `t2`：`a`、`b` 范围不重叠，默认扫 50001 行 297ms，`FORCE INDEX(idx_a)` 扫 1000 行 2.44ms |
| `raw/04-slow-log-raw.txt` | 生产版·陈旧统计 | `Cardinality` 停在 100、`ANALYZE` 后更新到 20000；**此组数据未复现"统计错导致选错索引"，正文如实标注** |
| `raw/05-aggregate.txt` | 生产版·慢日志 | 慢日志原始条目（`Query_time` / `Rows_examined` / `Rows_sent`）；mysqldumpslow 按总耗时/次数聚合；`-t 10` 数组越界的真实报错 |
| `raw/06-digest-profile.txt` | 生产版·逐段耗时 | `performance_schema` digest 聚合（`SUM_TIMER_WAIT` 皮秒 → 毫秒）；`SHOW PROFILES` + `SHOW PROFILE CPU, BLOCK IO` |
| `raw/07-failures.txt` | 生产版·失败路径 | `ERROR 1176` 索引不存在、`ERROR 1146` 表不存在、`ANALYZE` 失败写进 `Msg_type` |

## 口径与漂移

- **实测环境**：上述回显是远程真实输出，不是预期值；时间戳与耗时受共享机器负载影响，正文用"量级"而非精确毫秒对比。
- **两种翻转要分清**：`02` 与 `03` 是同一条 SQL 在不同数据分布上的相反结论；正文两处都贴了，用来证明"FORCE INDEX 不是通用解"。
- **陈旧统计的边界**：`innodb_stats_auto_recalc=OFF` 让 `Cardinality` 卡在旧值，但本组查询计划没变（只改了代价估算）；正文没有声称"统计错直接导致选错计划"。
- **单位换算**：`performance_schema` 的 `*_TIMER_WAIT` 单位皮秒，`/1e9` 得毫秒；`SHOW PROFILE` 的 `Duration` 已是秒。
- **已弃用工具**：`SHOW PROFILE` 在 MySQL 8.0 标记弃用，正文注明只演示口径，线上应改用 `performance_schema`。
- **可退**：`SET GLOBAL long_query_time=10` 恢复阈值；`SET GLOBAL slow_query_log=OFF` 关慢日志；`FORCE INDEX` 只在测试语句中使用，未进业务代码；远程对象按约定未清理。

# 44.30-mysql-emergency：应急手册的可复现实验

[44.30 MySQL 应急手册](../../../v2/L4-组件与技术/44-数据库/44.30-MySQL应急手册.md) 的配套代码。分两层：

- **原理版**：`principle/main.go` 用 `atomic.Bool` + channel 模拟「kill 只置位、线程只在检查点看状态」，42 行 `go run` 可跑；
- **生产版**：远程 MySQL 8.0.46（Docker 容器）跑真实巡检、长事务回滚、`Sending to client`、Rewriter SQL 改写、临时表 join 对照。

## 跑法

### 原理版（本机）

```bash
cd tools/examples/44.30-mysql-emergency/principle
go run main.go
```

真实输出：`raw/principle-kill-flag.txt`。不依赖数据库。

### 生产版（远程 Linux，MySQL 8.0.46）

实验机：Ubuntu 24.04.1 / Docker / mysql:8.0.46，容器 `luban4430-mysql`（不映射端口，仅 `docker exec`）。仓库脚本在 `production/`：

| 文件 | 作用 |
|---|---|
| `setup.sql` | 建库 `luban4430`、qr_demo/t1/t2_range（只创建，不删除已有对象） |
| `timeline.sh` | 5 万行长事务 → 巡检 → KILL → 回滚时间线 |
| `production/rewrite.sql` | Rewriter 插件规则、命中警告、失败路径与停用回退 |
| `production/temp-table.sql` | 直接 join 与临时表 join 的 EXPLAIN ANALYZE 对照 |
| `production/sending-to-client.sh` | 57.2MB 结果集下 `KILL QUERY` 无效、`KILL CONNECTION` 退出 |
| `code/run.sh` | 本机 Docker 原四组实验（旧版，仍可用） |

远程执行前先 `export LUBAN4430_PW=<实验库 root 密码>`，再由各脚本从环境变量读取，不把凭据写进仓库。执行方式见各脚本头部；本轮按用户约定**未删除任何远程容器、镜像、数据库对象或实验产物**。脚本本身不删除远程对象。

## 真实输出

### 1. 值班时间线（raw/timeline-remote.txt）

```text
19:18:59 告警：业务反馈订单表更新卡住，值班开始
19:19:01 T0+3s 大事务已出现，线程 id=43，trx_rows_modified=50000
19:19:02 conns=3 running=2 trx=1 big_trx=1 lock_waiters=0
19:19:03 ROLLING BACK rows_modified=20848
19:19:03 事务从 innodb_trx 消失，回滚结束
```

### 2. Rewriter 改写（raw/rewrite-remote.txt）

插件真名是 `Rewriter`，不是 `query_rewrite`；8.0.46 的 `rewrite_rules` 表**没有 `hits` 列**。命中证据是 `SHOW WARNINGS` 的 Note 1105 与 `Rewriter_number_rewritten_queries`，不是查 hits：

```text
Level  Code  Message
Note   1105  Query 'SELECT * FROM qr_demo WHERE id + 1 = 42' rewritten to
             'SELECT * FROM qr_demo WHERE id = 42 - 1' by a query rewrite plugin
Rewriter_number_rewritten_queries  3
```

失败路径：`replacement` 的 `?` 多于 `pattern` → `ERROR 1644 (45000): Loading of some rule(s) failed.`，`Rewriter_reload_error=ON`，message 是 `Replacement has more parameter markers than pattern.`；回退是把 `enabled` 设 `NO` 后重新 `CALL query_rewrite.flush_rewrite_rules()`，`Rewriter_reload_error` 回到 OFF。

### 3. 临时表加速对照（raw/temp-table-remote.txt、raw/temp-profiles-remote.txt）

**本次未复现「快 70 倍」**：8.0.46 用 hash join，直接 join 的 `EXPLAIN ANALYZE` 是 110ms；物化 2000 行后 join 的 `actual time=47.3ms`，但 `SHOW PROFILES` 显示物化 `INSERT` 自己要 78.6ms，加建表和 join 共约 87.9ms，比直接 join 的 44.5ms 还慢。课程里 100 万行、5.7 BNL 的 71 秒结论需要旧版执行方式，本次未复现，正文已如实标注。

```text
Query_ID  Duration    Query
1         0.04449650  direct join
2         0.00093625  CREATE TEMPORARY TABLE
3         0.07863900  INSERT INTO temp_t2 SELECT ...
4         0.00829350  join temp_t2
```

### 4. Sending to client（raw/sending-remote.txt）

```text
67  Query  4  Sending to client  SELECT * FROM luban4430.big
-- KILL QUERY 后 2 秒
67  Query  7  Sending to client
-- KILL CONNECTION
still_there 0
```

## 文件与跑法

| 文件 | 作用 |
|---|---|
| `principle/main.go` | Go 原理版：`atomic.Bool` 置位 + 容量为 2 的 channel 模拟 `net_buffer` |
| `code/run.sh` | 本机 Docker 复现长事务回滚、`Sending to client`、巡检 SQL、计数器 |
| `production/setup.sql` | 远程库 luban4430 建表：qr_demo/t1/t2_range/big |
| `production/rewrite.sql` | Rewriter 规则、Note 1105 命中证据、ERROR 1644 失败路径与回退 |
| `production/temp-table.sql` | hash join / 临时表 join 对照与 ERROR 1050 失败路径 |
| `production/timeline.sh` | 5 万行长事务的时间线、巡检、kill、回滚 |
| `production/sending-to-client.sh` | 57.2MB 结果集下 KILL QUERY 无效、KILL CONNECTION 有效 |

远程复现脚本只创建自己的库和会话，**不删除远程任何对象**；重新灌数用 `INSERT IGNORE`，重新载入规则用 `enabled='NO'` 而非 `DELETE`。`code/run.sh` 是本机 Docker 实验，会清理它自己创建的临时容器。

## 浮动与假设

- 线程 id、trx_id、耗时随机器漂移；看 `trx_rows_modified` 下降趋势、`still_there=0` 和状态变化。
- 远程机 1 vCPU / 2GB，临时表对照受 hash join 版本影响，不能把 44.5ms 当线上阈值。
- 本机 2026-11-28 的 RSS / cgroup 差值来自另一次 60.5MB 实验；正文已标注来源，不冒称远程实测。
- query_rewrite 的规则用固定 id（9001/9002）可重跑；8.0.46 没有 hits 列，别拿旧版本教程的 SQL 直接查。

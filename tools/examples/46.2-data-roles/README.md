# 46.2-data-roles：主数据 / 副本 / 派生，三种恢复各跑一遍

[46.2 数据角色](../../../v2/L4-组件与技术/46-数据架构/46.2-数据角色.md) 的配套实验包。一个核心问题贯穿全部内容：**这份数据丢了，靠哪份东西、花多久、能恢复到几点。**

| 目录 | 是什么 | 依赖 |
|---|---|---|
| `principle/` | 原理层：一条链路的最坏陈旧上界与重建成本（Go，60 行） | Go 1.24+ |
| `sql/` | 建表、造数、派生层重算 v1/v2、对账 | — |
| `rolecheck/` | 生产层：连真实 MySQL 的角色体检工具，按角色切换检查项，退出码接监控 | Go 1.24+、`go-sql-driver/mysql` |
| `run.sh` | 编排：起主从两个 MySQL 8.0 实例，跑全部七个场景 | Docker、`mysql`/`mysqlbinlog` 命令行 |

## 环境

| 项 | 值 |
|---|---|
| MySQL | `8.0.46`（`mysql:8.0` 镜像，`SELECT VERSION()` 实测） |
| `binlog_format` | `ROW` |
| `binlog_row_image` | `FULL` |
| `binlog_expire_logs_seconds` | 2592000（默认 30 天） |
| 主库端口 | 3406（容器 `m462-master`，`server-id=1`） |
| 从库端口 | 3407（容器 `m462-replica`，`server-id=2`） |
| 宿主机工具 | `mysql` 26.7.0、`mysqlbinlog` 26.7.0（Homebrew；读 8.0 的 binlog 没问题，binlog v4 格式向下兼容） |

数据是合成数据：200 笔订单，跨 `2026-12-01` ~ `2026-12-06`，总额 `42599.00`，已支付 `14073.00`，已取消 67 笔。行数与金额由递归 CTE 固定生成，**换任何机器跑都是同一组对账数字**——这是三种恢复方式能互相印证的前提。

## 跑法

```bash
cd tools/examples/46.2-data-roles

./run.sh up          # 只起两个实例（已存在则复用）
./run.sh demo        # 主实验：备份 → 并发写 → 误操作 → 定位 → 影子库演练 → 恢复 → 对账
./run.sh wrong-pos   # 失败路径 A：位点不与备份同源（依赖 demo 留下的文件）
./run.sh replica     # 副本：重建 → 主库写副本见 → 关只读被写入 → 1062 → 修复
./run.sh derived     # 派生：重算计时 → 口径变化 → 手改被抹掉
./run.sh check       # 角色体检（健康态，主库 + 副本两个视角）
./run.sh drift       # 配置漂移：binlog_format 改 MIXED，体检翻红
./run.sh purge       # 失败路径 B：binlog 被清，客户端回放与副本重连双双 1236
./run.sh down        # 停掉两个容器
```

每个场景开始时都会 `reset`（重建 `shop` 库、换一个干净的 binlog 文件），所以场景之间互不影响，**除了 `wrong-pos`**：它要用 `demo` 留下的 `dump.sql` / `pitr.pos` / `late.pos` / `bad.pos`，请在 `demo` 之后立刻跑。

前置条件：

- Docker 能跑 `mysql:8.0`（本机实测 8.0.46）；首次启动初始化数据目录约 40–60 秒，脚本要求连续三次 ping 成功才判就绪（初始化阶段那个临时 `mysqld` 也会应 ping，只 ping 一次会踩到"临时实例已退出、正式实例未起来"的缝）。
- 宿主机有 `mysql` 和 `mysqlbinlog` 命令行（脚本用它们在容器外解析 binlog）。
- 有 `python3`（只用来算重算耗时）。
- 端口 3406 / 3407 未被占用，可 `MPORT=3416 RPORT=3417 ./run.sh demo` 覆盖。

中间产物（dump、binlog 副本、解析结果、恢复 SQL）都在仓库 `.cache/m462/`，可随时删掉重来。

## 真实输出（本机粘贴，节选）

### 主实验：备份 + 回放到误操作前一秒

```text
[46.2] === 第 1 步：一致性备份（此刻位点 binlog.000012:9160） ===
[46.2] 备份完成 11504 字节，位点 binlog.000012 9160
[46.2] === 第 2 步：备份期间业务没停——写入 5 笔新订单 ===
205	43251.40
[46.2] === 第 3 步：误操作——补贴回滚脚本 WHERE 少写一层，180 笔被清零 ===
205	4199.50
[46.2] === 第 4 步：在 binlog 里找出这笔事务从哪开始 ===
[46.2] 误操作事务起点 stop-position=9662；备份位点 start-position=9160
[46.2] === 第 5 步：影子库演练（先在 shop_dry 上把恢复脚本跑一遍）===
导入备份后	200	42599.00
[46.2] 回放 [9160, 9662) 完成：70 行 SQL
回放增量后	205	43251.40
[46.2] === 第 6 步：真恢复（drop + 导入 + 回放到误操作前） ===
rows_cnt	amt	amt_paid	cnt_canceled
205	43251.40	14620.50	68
[46.2] === 第 7 步：把派生层也重建一遍（它是派生，不许从备份恢复）===
src	rows_cnt	paid_amt
主数据 orders	205	14620.50
派生 dws（应相等）	205	14620.50
diff_rows	diff_amt
0	0.00
```

误操作那笔事务在 binlog 里（`### WHERE` 是旧值，`### SET` 是新值，靠 `binlog_row_image=FULL`）：

```text
# at 9662
... Query	thread_id=179
BEGIN
# at 9742
... Table_map: `shop`.`orders` mapped to number 519
# at 9801
... Update_rows: table id 519 ...
### UPDATE `shop`.`orders`
### WHERE
###   @1=1
###   @2=1001
###   @3=2
###   @4=33.01
###   @5='2026-12-01 00:37:00'
### SET
###   @1=1
###   @2=1001
###   @3=2
###   @4=0.00
###   @5='2026-12-01 00:37:00'
```

同一个 binlog 文件里 `### UPDATE` 共 180 段（`grep -c` 实测），全部属于 `[9662, 19953)` 这一笔事务。

### 失败路径 A：位点不与备份同源

```text
[46.2] 备份文件里记的位点：binlog.000012:9160
[46.2] 现取的位点（备份做完之后）：binlog.000012:9583  —— 中间隔着 5 笔正常写入
[46.2] 回放 [9583, 9662) 完成：29 行 SQL
用晚到的位点恢复	200	42599.00
误操作前应该是	205	43251.40
```

### 失败路径 B：binlog 被 purge

```text
[46.2] 已 purge 到 binlog.000010：位点 binlog.000009:10312 所在的文件没了
[46.2] --- 客户端想回放这段增量 ---
  ERROR: Got error reading packet from server: Could not find first log file name in binary log index file
[46.2] --- 副本断线久了，还想从旧位点续上 ---
           Replica_IO_Running: No
          Replica_SQL_Running: Yes
                Last_IO_Error: Got fatal error 1236 from source when reading data from binary log: 'Could not find first log file name in binary log index file'
```

### 副本：重建、被写入、修复

```text
[46.2] 副本已按 binlog.000014:10817 接上，只读开关已打开
           Replica_IO_Running: Yes
          Replica_SQL_Running: Yes
          Exec_Source_Log_Pos: 10817
        Seconds_Behind_Source: 0
副本读到	4001	520.00
[46.2] 副本现在的只读状态：read_only=0 super_read_only=0
          Replica_SQL_Running: No
        Seconds_Behind_Source: NULL
1062	Worker 1 failed executing transaction 'ANONYMOUS' at source log binlog.000014, end_log_pos 11408; Could not execute Write_rows event on table shop.orders; Duplicate entry '4002' for key 'orders.PRIMARY', Error_code: 1062; handler error HA_ERR_FOUND_DUPP_KEY; the event's source log binlog.000014, end_log_pos 11408
[46.2] 修复——删分叉行、把只读开回去、重启复制线程
          Replica_SQL_Running: Yes
        Seconds_Behind_Source: 0
修复后	4002	88.00
  app  写入：ERROR 1290 (HY000) at line 1: The MySQL server is running with the --read-only option so it cannot execute this statement
副本上多出来的本地行	4004
  root 写入：ERROR 1290 (HY000) at line 1: The MySQL server is running with the --super-read-only option so it cannot execute this statement
```

### 派生：重算与口径变化

```text
  重算耗时 117.7 ms
主数据 orders	200	14073.00
派生 dws（应相等）	200	14073.00
diff_rows	diff_amt
0	0.00
v1：GMV 只算已支付	200	14073.00
  （换口径后重算）
v2：GMV 含取消单	200	42599.00
被人手改过	2026-12-01	999999.00
重算之后	2026-12-01	2273.47
```

### rolecheck：健康 vs 配置漂移

```text
✅ 主数据 log_bin=ON             备份之后的变化还在 binlog 里，能回放到误操作前那一秒
✅ 主数据 binlog_format=ROW/FULL 行级 + 全镜像：能精确回放，也能看到被改成什么
✅ 主数据 备份新鲜度             最近一次演练通过的备份 0.0 小时前（mysqldump --single-transaction --source-data=2，位点 binlog.000007:10312）
✅ 副本   副本角色               1 个副本连着（只读镜像，丢了从主库重新同步）
✅ 派生   对账                   行数 200=200，已支付金额 14073.00=14073.00
✅ 派生   新鲜度                 上次重算在 3 秒前；重算 SLA 要比“最坏能旧多久”小
结论：全部通过——主数据能恢复到 RPO 内，副本在线，派生能重算。
```

```text
❌ 主数据 binlog_format          现在 MIXED：语句级日志回放会重跑 SQL，结果可能和当时不同
结论：1 项不通过——照现在的状态，这份数据丢了补不回来，或者已经对不上账。
[46.2] rolecheck 退出码 1（1 = 有硬失败，可直接接监控）
```

### 原理层

```bash
cd principle && go run .
```

```text
层                     角色         本跳延迟      路径陈旧  全量重建
订单主库（MySQL）      主数据       0.0s      0.0s  —(源头，只能靠备份)
同城只读副本           副本         0.5s      0.5s  27 分钟
跨地域副本             副本         2.0s      2.0s  27 分钟
数仓明细层（DWD）      派生        60.0s     60.0s  40 分钟
数仓汇总层（DWS）      派生       300.0s    360.0s  7 分钟
搜索索引               派生         5.0s     65.0s  5 分钟
Redis 缓存             缓存       600.0s    600.0s  1 分钟

最坏能旧多久：600.0 秒
路径：订单主库（MySQL） → Redis 缓存
如果把所有层的延迟直接相加，会得到 967.5 秒——那是错的：兄弟分支是并行的，不是串行的。
```

## 哪些数能抄，哪些不能

| 项 | 值 | 性质 |
|---|---|---|
| MySQL 版本 | 8.0.46 | 环境相关；`--source-data=2`、`SHOW REPLICA STATUS`、`PURGE BINARY LOGS` 在 8.0+ 通用（8.4 起 `SHOW MASTER STATUS` 改名为 `SHOW BINARY LOG STATUS`，`CHANGE REPLICATION SOURCE TO` 在 8.0.23+ 可用） |
| 订单表数字 | 200 行 / 42599.00 / 14073.00 / 67 笔取消 | **合成数据**，由递归 CTE 生成，可复现 |
| 备份大小 | 11504 字节，11506 字节等 | 与当日 binlog 位点同源，每次跑都会变；只作量级参考 |
| binlog 位点 | `binlog.000012:9160`、`binlog.000014:10817` 等 | **每次跑都不同**（`reset` 会 flush 一个干净文件）；同一段里的位点、行数、金额是同一次运行的成套数字 |
| 重算耗时 | 117.7 ms / 153.1 ms | **本机实测，200 行**，不能外推到大数据量 |
| 重建吞吐 0.5 GB/s | 原理层的设计假设 | 不是基准测试，换成自己的数字结论不变 |
| 副本延迟 | 0 秒 | 本机两容器同机，网络延迟可忽略；跨机房不成立 |

## 关键结论

1. **恢复是一段区间**：`[备份位点, 误操作事务起点)`，左闭右开。少一位漏行，多一位把误操作再演一遍。
2. **位点必须与备份同源**：用"备份做完之后现取"的位点，会静默丢掉备份期间的全部写入（本例 5 行 / 652.40）。
3. **验收不能只看行数**：`UPDATE` 类误操作行数不变，要对行数、金额、分组计数三个维度，并与误操作前的基准比。
4. **副本可重建，但"只读"要管三处**：`read_only`、`super_read_only`、应用账号不给 `SUPER`；缺一条就会分叉并撞上 1062。
5. **派生只能重算**：重算耗时随数据量放大，重算结果随口径变化——所以它既不能当备份，也不能当副本。
6. **"有备份"必须变成"跑过恢复"**：账本记 `verified=1`，检查工具把未演练判成硬失败，退出码接监控。

## 原始输出

本目录正文引用的一段完整执行日志：`.cache/m462/` 下的 `dump*.sql`、`replay*.sql`、`scan.txt`（binlog 解析结果）、`before.txt`/`after.txt`/`recovered.txt`（对账基准）。`scan.txt` 可用 `mysqlbinlog --base64-output=decode-rows -v --start-position=<P> <binlog>` 重新生成。

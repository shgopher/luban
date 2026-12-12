# 44.26-mysql-lifecycle：一条 SQL 的一生（Server 层 + InnoDB 日志）

[44.26 MySQL 一条 SQL 的一生](../../../v2/L4-组件与技术/44-数据库/44.26-MySQL一条SQL的一生.md) 的配套实验，分三层：

1. **原理版**：`principle/main.go` 用两个文件模拟 redo / binlog，`CRASH_AT` 注入 A/I/B/C 四个崩溃点，直接读出恢复动作；
2. **本地生产版**：`code/run.sh` 起一次性 MySQL 8.0.46，跑参数默认值、一个 update 的 binlog 形态、`rows_examined`、四个 LSN（双 1 与 `=0` 对比）；
3. **远程生产版**：`code/crash-remote.sh`、`code/semisync-remote-part3.sh` 在远程 Linux 上做真实 `kill -9` 崩溃恢复、半同步确认/退化/恢复与切主；原始回显在 `raw/`。

## 一、原理版：两阶段提交四个崩溃点

```bash
cd tools/examples/44.26-mysql-lifecycle
for s in A I B C; do echo "===== CRASH_AT=$s ====="; CRASH_AT=$s go run ./principle/main.go; done
```

输入固定为 `XID=40，status: 0→1`，输出见 `raw/principle-2pc-2026-12-13.txt`：

```text
===== CRASH_AT=A =====
输入：XID=40，status: 0→1，崩溃点=A
恢复动作：redo 只有 PREPARE + binlog 不完整 → 回滚，status=0
===== CRASH_AT=B =====
恢复动作：redo 只有 PREPARE + binlog 完整(Xid) → 补提交，status=1
===== CRASH_AT=C =====
恢复动作：redo 有 COMMIT → 直接提交，status=1
```

这是机制演示，不是 MySQL 源码：文件代替日志，环境变量代替崩溃时刻。它回答“判据怎么走”；生产版回答“真机上是不是这样”。

## 二、本地生产版：一次性 MySQL

```bash
bash code/run.sh                 # 默认端口 33199
PORT=33197 bash code/run.sh      # 33199 被占用时换一个
```

前置：Docker 在跑（`mysql:8.0`，镜像约 600MB）、`mysql` 与 `mysqlbinlog` 在 PATH。脚本 `--rm` 起容器、结束清掉本次容器；`long_query_time` 与 `innodb_flush_log_at_trx_commit` 只在容器内改。

关键回显：

```text
| binlog.000003 | 236 | Query       | 1 | 325 | BEGIN                     |
| binlog.000003 | 325 | Table_map   | 1 | 378 | table_id: 85 (lifecycle.t) |
| binlog.000003 | 378 | Update_rows | 1 | 432 | table_id: 85 flags: STMT_END_F |
| binlog.000003 | 432 | Xid         | 1 | 463 | COMMIT /* xid=40 */        |

Log sequence number          36947884
Log flushed up to            36947758
Pages flushed up to          29547154
Last checkpoint at           29547154
```

## 三、远程生产版：kill -9、半同步与切主

远程环境：Ubuntu 24.04 / Docker 29.10.2 / 1 vCPU / 1.9GiB 内存，MySQL 8.0.46 容器 `luban4426-m1`、`luban4426-rep`。**实验只创建、读取、写入；结束时源库容器只 `stop`，没有删除远程任何对象。**

```bash
# 在远程机器上（容器名/端口已固定，重跑前确认不冲突）
bash code/crash-remote.sh          # kill -9 后已提交事务仍在、未提交事务回滚
bash code/semisync-remote-part3.sh # 半同步确认、超时退化、恢复、切主
```

### kill -9 现场（`raw/remote-crash-2026-12-13.txt`）

```text
-- 已提交 UPDATE ...，kill -9 前后 --
1
1
binlog.000003 1147  Xid  1  1178  COMMIT /* xid=20 */

-- 未提交事务（BEGIN; UPDATE c=99; SLEEP(20); COMMIT）--
ERROR 2026 (HY000) at line 1: TLS/SSL error: unexpected eof while reading
-- 重启后 c 仍是 1，binlog 事件序列没有变化 --
```

边界：容器能精确演示“提交前 / 提交后”，无法把进程掐死在 prepare 与 binlog fsync 之间，三个中间态用原理版注入，不冒充实机现场。

### 半同步现场（`raw/remote-semisync-2026-12-13.txt`）

```text
Rpl_semi_sync_source_status   ON
Rpl_semi_sync_source_clients  1
Rpl_semi_sync_source_yes_tx   2
-- INSERT INTO semi_t VALUES (1,'acked-by-semi-sync') --
Rpl_semi_sync_source_yes_tx   3
1   acked-by-semi-sync

-- 停从库 IO 线程后再插一行 --
elapsed=3.04 s
Rpl_semi_sync_source_status   OFF
Rpl_semi_sync_source_no_tx    1
-- 从库此刻只有 id=1 --

-- 恢复 IO 线程并追平 --
1  acked-by-semi-sync
2  degraded-to-async
Rpl_semi_sync_source_status   ON

-- docker stop 源库（不删容器），切从库 --
1  acked-by-semi-sync
2  degraded-to-async
binlog.000003  1277
3  promoted-replica-write
```

`raw/remote-semisync-part2-2026-12-13.txt` 保留了一次真实踩坑：复制从错误位点开始，从库回放 `CREATE TABLE` 时报 `ERROR 1049 (42000): Unknown database`，重新用 `SHOW MASTER STATUS` 对位后才跑通。这个失败回显也是交付物的一部分。

## 哪些数会漂

| 数 | 是否漂 | 说明 |
|---|---|---|
| 四个 LSN 的绝对值 | 漂 | 每次启动基线不同，只比较 `LSN − checkpoint`、`LSN − Log flushed` |
| `Modified db pages` | 漂 | 后台刷脏在跑，本机见过 43~614 |
| `query_time_s` | 漂 | 本机 0.007~0.009 秒 |
| binlog 文件名 / 位点 / `table_id` / `xid` | 漂 | 每次启动都不同，事件类型与顺序不变 |
| 半同步超时实测 `elapsed` | 漂 | 设 3000ms 时本机 3.04s，随负载变化 |
| 参数默认值 | 不漂 | 同版本固定；小版本升级可能变，尤其 `innodb_max_dirty_pages_pct` |
| `rows_examined=20000` | 不漂 | 由数据量与索引决定 |

## 两个坑

- 慢日志可见性：打开慢日志、执行语句、读 `mysql.slow_log` 必须分三次连接；同一条连接里刚写的行不一定可见。
- 远程复制起点：从库必须从源库 `SHOW MASTER STATUS` 的当前位点接起；从事务中间开始会报 `ERROR 1049`。远程脚本故意保留了这个失败回显。

# 18.3 复制日志：语句 / 行 / 逻辑（可运行复现）

对应正文：[18.3 复制日志](../../../v2/L1-分布式原理/18-数据复制/18.3-复制日志.md)

本目录给出两层演示，各自能独立跑、独立回答一个问题。

## 原理版（根目录 `main.go`）

纯 Go 标准库模拟一条 `UPDATE` 被写成三种日志、再被重放的过程，回答「它怎么动」。`RAND()` 的环境差异用固定种子模拟（种子 1 为主库、种子 2 为备库），因此两端输出逐字一致。

| 演示 | 输入 | 真实结果 |
|---|---|---|
| STATEMENT | 一条 `UPDATE ... RAND()` | 主库 score=81，备库重放 score=86，静默分叉 |
| ROW | before/after 镜像 | 重放 score=81，一致 |
| LOGICAL | `{t,op,pk,set}` | 按主键改列，重放 score=81，一致 |
| 体积 | 一条语句改 10 万行 | STATEMENT 60 B；ROW 15,200,000 B；LOGICAL 6,800,000 B |
| 无主键 | 1 万行表定位 `id=42` | 有主键 1 次比较；无主键最多 1 万次 |

```bash
cd tools/examples/18.3-replication-format
go run .            # 输出见 raw.txt（本机 go1.27.1/darwin）
```

远程交叉验证：Go 1.24.5 / Linux（`/tmp/luban183-verify/`）输出见 `raw-remote.txt`，与 `raw.txt` 逐字一致（`diff` 无差异）。

## 生产版 A（`production/run-mysql.sh`）

MySQL 8.0.46，回答「它怎么上线」。容器 `luban183-mysql`（宿主端口 13383，口令 `luban183Pass`），启动参数带 `--log-bin=mysql-bin --binlog-format=STATEMENT --binlog-row-image=FULL`。

```bash
docker run -d --name luban183-mysql -p 13383:3306 \
  -e MYSQL_ROOT_PASSWORD=luban183Pass mysql:8.0.46 \
  --server-id=183 --log-bin=mysql-bin --binlog-format=STATEMENT --binlog-row-image=FULL
cd production && bash run-mysql.sh luban183-mysql 13383 luban183Pass
```

真实回显见 `production/raw-mysql.txt`：

- STATEMENT：`mysqlbinlog -vv` 显示 `Query` 事件，内容是原样 SQL 文本；同一句隔 3 秒重放，`score` 从 1 变成 0，`changed_at` 从 `05:16:18.509892` 变成 `05:16:22.275027`。
- ROW：`Update_rows` 事件带 `### WHERE`（旧值）与 `### SET`（新值），`@3=77` 写死在日志里。
- MINIMAL：`WHERE` 只剩 `@1=42`，`SET` 只剩 `@2='shipped'`，下游拿不到旧 `score`。
- 无主键：`EXPLAIN UPDATE ... WHERE score=42` 的 `type=ALL`、`rows=4`。
- 可退：`SET GLOBAL binlog_row_image=FULL; SET GLOBAL binlog_format=STATEMENT;` 并复查变量。

宿主机需要 `mysqlbinlog`（MySQL 8.0 官方容器镜像里没有该命令）；脚本用 `docker cp` 把 binlog 文件拷出来再解析。远程 MySQL 8.0.46 交叉验证见 `production/raw-mysql-remote.txt`：`SHOW BINLOG EVENTS` 里 STATEMENT 是 `Query` + UPDATE 原文，ROW 是 `Update_rows` + `Table_map`。远程只新建了容器 `luban183-mysql-remote`，未删除任何内容。

## 生产版 B（`production/run-postgres.sh`）

PostgreSQL 16.4，打开 `wal_level=logical`，回答「逻辑事件长什么样、缺复制标识时会缺什么」。

```bash
docker run -d --name luban183-pg -p 15432:5432 \
  -e POSTGRES_PASSWORD=luban183Pass docker.m.daocloud.io/library/postgres:16.4 \
  -c wal_level=logical -c max_replication_slots=10 -c max_wal_senders=10
cd production && bash run-postgres.sh luban183-pg
```

真实回显见 `production/raw-postgres.txt`：

- `REPLICA IDENTITY FULL` 时，UPDATE 事件带 `old-key` 与 `new-tuple`。
- 没设复制标识时，UPDATE 事件只有新值，没有 `old-key`。
- 可退：脚本末尾 `pg_drop_replication_slot('luban183_slot')`，`pg_replication_slots` 返回 0 行。

## 浮动说明

- 原理版输出与 Go 版本无关（只用固定种子与标准库），两端逐字一致。
- MySQL 的 `RAND()` 值、`changed_at`、binlog 文件名与位点会随运行时刻变化；请看「是否分叉」和事件类型，不要背具体数字。
- PostgreSQL 的 LSN、事务号（xid）每次运行都不同；看事件里有没有 `old-key`。
- 文章里的 60 B / 152 B / 68 B 来自原理版自造的最小日志结构，不是 MySQL binlog 事件的实际字节数；两种口径不要混用。

## 插图

- `../../../assets/18.3/replication-formats.svg`：一条 UPDATE 的三种日志与重放结果。
- `../../../assets/18.3/logical-subscription.svg`：逻辑事件被多个下游选择性订阅。

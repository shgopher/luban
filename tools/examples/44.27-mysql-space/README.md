# 44.27 示例：InnoDB 表空间、空间回收与在线 DDL

对应节：[44.27 InnoDB 表空间、空间回收与在线 DDL](../../../v2/L4-组件与技术/44-数据库/44.27-InnoDB表空间与在线DDL.md)

这个示例区有两层演示：**原理版**用 Go 真的写一个固定长度文件，展示 `DELETE` 不改文件长度、重建才缩短；**生产版**用 MySQL 8.0.46 容器跑出全部空间、DDL、分区和复制表的数字。两层数字各自独立成立，不互相冒充。

## 跑法

```bash
cd tools/examples/44.27-mysql-space

# 原理版：不需要 MySQL，go run 即可
go run principle/main.go

# 生产版：需要 Docker，不需要宿主机 mysql 客户端
bash code/run-remote.sh

# 复跑时换一个容器名，避免和上一次的现场撞名
NAME=luban4427-rerun bash code/run-remote.sh
```

生产版默认创建容器 `luban4427-mysql`、数据库 `luban4427`，不映射端口，全部命令走 `docker exec`。脚本**不删除**容器、镜像、数据库、日志和实验产物；要再跑一遍就换 `NAME`。它也能通过 stdin 交给远程服务器的 `bash -s`，不依赖宿主机上的 MySQL 客户端。

旧脚本 `code/run.sh` 仍保留：它走端口映射，需要宿主机有 `mysql` 客户端，并在退出时清理自己创建的本地容器。新稿的数字以 `code/run-remote.sh` 为准。

## 文件

| 文件 | 作用 |
|---|---|
| `principle/main.go` | 原理版：8 个记录槽的 `DELETE` 与 `REBUILD`，真实写文件 |
| `code/run-remote.sh` | 生产版总编排：起 MySQL 8.0.46 → 跑 7 组实验 → 保留现场 |
| `code/01-space.sql` ~ `05-fragment.sql` | 旧编排用的分题 SQL，仍可单独执行 |
| `raw/principle.txt` | 原理版真实回显 |
| `raw/local-run.txt` | 本机 Docker 完整回显（本书正文数字以此为准） |
| `raw/remote-run.txt` | 远程共享机回显：跑到第 3 组时被外部进程执行 `SHUTDOWN` 截断，保留作为环境记录 |

## 环境

- 镜像 `mysql:8.0.46`（镜像摘要 `sha256:7dcddc01f13bab2f15cde676d44d01f61fc9f99fe7785e86196dfc07d358ae2b`）
- `innodb_page_size=16384`、`innodb_buffer_pool_size=128M`、隔离级别 `REPEATABLE-READ`
- `innodb_online_alter_log_max_size=134217728`（128MB）
- `secure_file_priv=/var/lib/mysql-files/`
- 完整回显的宿主：macOS + Docker Desktop；远程 Ubuntu 24.04 跑到第 3 组时被外部 shutdown 中断，未用它的数字

## 真实输出摘要

原理版：

```
初始：8 条，文件 128 字节
DELETE 偶数 id 后：4 条有效，文件 128 字节
REBUILD 后：4 条有效，文件 64 字节
```

空间回收（1 万行表）：

| 阶段 | `FILE_SIZE`（字节） | 页数 |
|---|---:|---:|
| 初始 | 10485760 | 640 |
| 删一半后（`rows_left=5000`） | 10485760 | 640 |
| `OPTIMIZE TABLE` 后 | 7340032 | 448 |
| `TRUNCATE TABLE` 后 | 131072 | 8 |

`TRUNCATE` 本机用时 114ms。`DATA_LENGTH=2.52MB`、`DATA_FREE=4.00MB` 在删一半前后都不变，所以别拿它们当碎片率。

插入顺序（各 5 万行）：顺序 20971520 字节 / 1280 页，随机 28311552 字节 / 1728 页，随机多占 35% 的页。

在线 DDL：`DDL_OK_COUNT=6`、`DDL_ERROR_COUNT=5`。重建前后 `FILE_SIZE` 为 9437184 → 7340032 字节（576 → 448 页）。五条报错对应 1845、1221、1846（三种原因）。

分区：四分区行数 365/366/364/0；`DROP PARTITION p2023` 用时 99ms，行数 1095 → 730；`YEAR(ftime)=2024` 实测扫四个分区；主键不含分区字段报 `ERROR 1503`。

复制表（5 万行，17825792 字节）：`LIKE+INSERT` 401ms，导出 127ms + 导入 377ms，`mysqldump|mysql` 577ms，可传输表空间 843ms；`dst_ts.cfg` 850 字节，import 后仍留在库目录。

共享表空间：`ibdata1` 空实例 12582912 字节 → 灌 10 万行 79691776 字节 → `DROP TABLE` 后仍是 79691776 字节。

## 数字怎么浮动

| 数字 | 稳定性 | 说明 |
|---|---|---|
| 10485760 / 7340032 / 131072 | 稳定 | 同一份数据和页大小下可复现 |
| 20971520 / 28311552 | 稳定 | 两次独立运行字节数一致；行数估算会漂 |
| `TABLE_ROWS` | 会漂 | `information_schema` 是采样估算，实测读到过 9945 / 9692 / 4896 |
| 四条复制路线耗时 | 会漂几倍到几十倍 | 本机容器无网络无并发；只比次序，不抄绝对值 |
| 数字 6 / 5 | 8.0.46 稳定 | 改版本前重跑 `02-ddl.sql`，错误码应一致、措辞可能变 |
| `YEAR(ftime)=2024` 不裁剪 | 8.0.46 实测 | 换版本前用 `EXPLAIN` 复核 |

## 未实测的边界

gh-ost 与 pt-online-schema-change 只在正文里作为"新表 + 增量同步 + 改名切换"的路线出现，**本示例没有跑过**。缺的条件：完整复制账号与 `binlog_format=ROW`（gh-ost）、Percona Toolkit 二进制（pt-osc）。缺这些条件时不给可抄参数；生产上要用，先在预发环境补齐条件再跑一次。

远程共享机曾被外部进程对容器执行 `SHUTDOWN`，所以 `remote-run.txt` 是截断记录。本书没有把那次中断当成实验结论，也没有清理远程容器、镜像或数据库。

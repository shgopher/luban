# 44.16 OLAP 与列式存储：可复跑示例

对应正文：[44.16 OLAP 与列式存储](../../../v2/L4-组件与技术/44-数据库/44.16-OLAP与列式存储.md)。

一目录一实验：原理版只靠 Go；生产版用同一份 CSV 灌进 MySQL 行存与 ClickHouse / Parquet 列存。所有大文件由脚本现场生成，不入库。

## 环境

- 原理版：本机 Go 1.27.1（darwin/arm64），无需任何服务。
- 生产版：远程 Ubuntu 24.04.1、Docker 29.10.2；MySQL 8.0.46（复用 `luban446-mysql`，只新建 `luban4416` 库）与 ClickHouse 24.8.14.39（复用 `luban444-ch`，只新建 `luban4416` 库）。
- 数据：`principle/main.go` 确定性生成 100 万行 CSV，字段顺序 `id,uid,amt,city,ts,flag`；行式与列式层用同一个文件。

## 跑法

```bash
cd principle
go run main.go /tmp/orders4416.csv     # 已存在则只读，不存在则生成

# 生产版在远程执行；脚本只创建自己的库与表，不删除任何已有对象
bash production/setup.sh              # 建库、建表、导入 CSV、导出 Parquet
bash production/run.sh                # 查询字节数、跳块、失败路径、可退开关
```

## 原始回显索引

| 文件 | 内容 |
|---|---|
| `raw/01-principle-output.txt` | Go 原理版：行 / 列字节与 min/max 跳块手算 |
| `raw/02-mysql-sizes.txt` | MySQL 版本、行存表 Data_length / Index_length |
| `raw/03-mysql-query.txt` | MySQL 的 EXPLAIN、聚合结果与 Handler_read 计数 |
| `raw/04-ch-all.txt` | HTTP 脚本一次采集的合并回显（按 `###` 分段，便于复跑对账） |
| `raw/04-ch-sizes.txt` | ClickHouse 版本、各列压缩 / 未压缩字节 |
| `raw/05-ch-query-bytes.txt` | ClickHouse 查询 read_bytes / result_rows |
| `raw/05-failure-mysql-column.txt` | MySQL 写错列名的 `ERROR 1054` |
| `raw/06-ch-skip.txt` | 排序键与 min/max 跳块前后的 read_bytes |
| `raw/07-parquet.txt` | Parquet 文件大小与投影查询字节数 |
| `raw/08-failure-*.txt` | 真实报错（列名写错、时间格式写错等） |
| `raw/09-rollback.txt` | 可退开关：`SELECT *` 改回显式列后的 read_bytes 回落 |

## 浮动说明

- `system.query_log.read_bytes` 统计的是解压后读取字节，和 `system.columns` 的磁盘字节不是同一口径；正文分别标注，不混用。
- MySQL `TABLE_ROWS` 是估算值，`Handler_read_next` 是本次会话的真实行数；正文只把行数当证据，不把估算行数当精确行数。
- 共享服务器上有其它实验同时运行；本实验只新建自己的库 / 表，不删除容器、数据或其它库。

## 用户约定

按约定，实验结束不删除远程任何对象；`production/teardown.sh` 仅提供命令清单，不在本次执行。

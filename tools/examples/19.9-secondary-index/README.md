# 19.9 二级索引与分区：可复跑示例

对应节：[19.9 二级索引与分区：本地索引、全局索引、索引滞后](../../../v2/L1-分布式原理/19-数据分区/19.9-二级索引与分区.md)

两层用同一批 6 笔订单（`A-1001-01/02`、`B-1001-03`、`A-1002-04/05`、`B-1002-06`），三处关键输入一致：点查 `A-1002-05`、重复键 `DUP-1`、孤儿索引 `GHOST-1`。落点分片号不同：原理版用 FNV-1a 取模，生产版 MySQL `PARTITION BY KEY` 用自己的哈希。

## 原理版：100 个内存分片

```bash
cd tools/examples/19.9-secondary-index
go vet main.go && go run main.go | tee raw.txt
```

- `raw.txt`：本机 Go 1.27.1 / darwin 的真实回显。
- `raw-remote.txt`：远程 Go 1.24.5 / linux 的真实回显，与本机逐字一致。
- 覆盖：点查读放大 100×、范围查扫 100 个桶、本地索引片内唯一 / 全局索引全局唯一、孤儿索引回表为空。
- 浮动说明：无随机数、无时钟，输出固定；`shard=50` 是 FNV-1a 取模的结果，换 Go 版本不应变化。

## 生产版：MySQL 8.0.46

```bash
# 本机（容器已存在时可跳过 run 这一步）
docker run -d --name luban199-mysql-local -p 13307:3306 -e MYSQL_ROOT_PASSWORD=luban199 mysql:8.0.46
docker exec -i -e MYSQL_PWD=luban199 luban199-mysql-local mysql -uroot --batch < prod/setup.sql
MYSQL_CONTAINER=luban199-mysql-local sh prod/run.sh > prod/raw-prod-local.txt 2>&1

# 远程（同一份 SQL scp 到 /tmp/luban199-verify/ 后在远端执行）
MYSQL_CONTAINER=luban199-mysql-remote sh /tmp/luban199-verify/run.sh > prod/raw-prod-remote.txt
```

- `prod/setup.sql`：只做 `CREATE TABLE IF NOT EXISTS` 和 `INSERT IGNORE`，可重复执行；不 `DROP`、不 `DELETE`。
- `prod/run.sh`：A1–A3 是三种点查 `EXPLAIN`，A6 是范围查 `EXPLAIN`，A4–A5 是唯一约束，B1–B3 是滞后与二次校验，B4 是漏写索引与对账，C1 是可退（改表名再改回）。
- `prod/raw-prod-local.txt` / `prod/raw-prod-remote.txt`：两端回显逐字一致（`p3` / `p0,p1,p2,p3` / `p1`、1062、`STALE_INDEX`、`row_order_id=NULL`、`missing_in_index=A-1003-07`、改名再改回）。
- 浮动说明：`lag_seconds=3600` 是脚本显式把 `indexed_at` 拨回一小时造成的，不是机器时钟误差；`EXPLAIN` 的 `rows` 值依赖统计信息，换数据量会变，本节只引用 `partitions` 与 `type` 两列。
- 启动期误报：容器刚起来就灌数会看到 `ERROR 2002 (HY000): Can't connect to local MySQL server through socket`；初始化完成后同一命令即通过，不是 SQL 错。

## 补测：一主一从下的读滞后

```bash
sh prod/replica.sh > prod/raw-replica.txt 2>&1
```

- 容器：`luban199-mysql-master`（13309）与 `luban199-mysql-replica`（13310），同一 Docker 网络 `luban199-repl`，GTID 复制。
- `raw-replica.txt` 回显：初始两端都是 `1 / NEW / 1`；`STOP REPLICA SQL_THREAD` 后主库同事务提交 `2 / PAID / 2`，主库读到 `2 / PAID / 2`、从库仍读到 `1 / NEW / 1`；`START REPLICA SQL_THREAD` 追平后从库读到 `2 / PAID / 2`。
- 读法：这里验证的是**读不到自己刚写的那一刻**，不是索引表与主表彼此不一致——两张表在同一个事务里被从库原子重放，所以从库看到的是一致的旧快照。
- 只新建两个容器和一个网络，未删除任何容器、镜像、目录或数据；容器与网络保留。

## 两端环境

| 端 | 系统 | Go | Docker | MySQL |
|---|---|---|---|---|
| 本机 | darwin/arm64 | 1.27.1 | 29.9.2 | 8.0.46 (`luban199-mysql-local`) |
| 远程 | linux/amd64 | 1.24.5 | 29.10.2 | 8.0.46 (`luban199-mysql-remote`) |

远程仅新建 `luban199-mysql-remote` 容器和 `/tmp/luban199-verify/` 目录；未删除远程任何容器、镜像、目录或数据。两端容器与库均保留，便于对照。

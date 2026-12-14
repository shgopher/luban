# 19.3 生产版：MySQL 8.0.46 的 RANGE 分区

对应正文：[19.3 范围分区](../../../../v2/L1-分布式原理/19-数据分区/19.3-范围分区.md)（生产版小节）。

## 它验证什么

原理版用整数演示路由逻辑；生产版换成真实 MySQL 8.0.46 的 `PARTITION BY RANGE`，把正文那句「范围分区是唯一能把范围查询做好的分区方式、代价是写热点」落成可抄可验的真实回显。

| 场景 | 命令/语句 | 真实结果 |
|---|---|---|
| 分区裁剪 | `EXPLAIN ... WHERE id BETWEEN 100000 AND 300000` | `partitions` 列显示 `p0,p1` |
| 点查 | `EXPLAIN ... WHERE id = 600000` | 只扫 `p2` |
| 写集中 | 连续单调写 910000+ | `EXPLAIN` 的 `partitions` 列只有 `p3` |
| 在线分裂 | `ALTER TABLE ... REORGANIZE PARTITION` | p3 拆成 p3a、p3b |
| 归档 | `ALTER TABLE ... DROP PARTITION p0` | p0 的 100000 整段消失 |
| 失败 A | 无 MAXVALUE 时插越界值 | `ERROR 1526 Table has no partition for value 900000` |
| 失败 B | 主键不含分区键列 | `ERROR 1503 A PRIMARY KEY must include all columns...` |

## 跑法

```bash
docker run -d --name luban231-mysql-range -e MYSQL_ROOT_PASSWORD=luban123 -e MYSQL_DATABASE=luban_range mysql:8.0.46
# 等就绪（mysqladmin ping 通过后再执行）
docker exec -i luban231-mysql-range mysql -uroot -pluban123 luban_range < demo.sql
docker exec -i luban231-mysql-range mysql --force -uroot -pluban123 luban_range < failures.sql
```

- `demo.sql`：建表 → 插入 → 分区裁剪 → 写集中 → 分裂 → 归档，正常路径。
- `failures.sql`：两条真实失败路径，`--force` 让 mysql 在报错后继续跑完。
- 可退：`DROP TABLE events` 回滚本演示；`DROP PARTITION p0` 是归档意义上的「退」（删一整段而非逐条 DELETE）。

## 真实输出

见 `raw.txt`（本机 MySQL 8.0.46 / docker）与 `raw-remote.txt`（远程 MySQL 8.0.46 / docker），两端语句回显一致。关键几行：

```text
1	SIMPLE	events	p0,p1	range	PRIMARY	PRIMARY	8	NULL	2	100.00	Using where
1	SIMPLE	events	p2	const	PRIMARY	PRIMARY	8	const	1	100.00	NULL
ERROR 1526 (HY000) at line 13: Table has no partition for value 900000
ERROR 1503 (HY000) at line 18: A PRIMARY KEY must include all columns in the table's partitioning function
```

## 前提与边界

- MySQL 8.0.17 起用 `EXPLAIN` 输出的 `partitions` 列取代 `EXPLAIN PARTITIONS`，本演示按 8.0.46 写。
- `MAXVALUE` 兜底分区必须存在，否则越界写入直接失败（失败路径 A）。
- 本演示只覆盖 `RANGE (id)`；`RANGE COLUMNS`（多列、按时间）在生产小节正文里交代，代码不重复展开。

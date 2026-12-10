# 49.3 权限中心：MySQL 方言版

[../schema.sql](../schema.sql) 的 MySQL 方言等价物。同一套表、同一套约束、同一份种子数据、同一组治理查询，只把方言写法换掉。**本目录所有输出都是在 macOS arm64 本机实跑的**，不是照文档抄的。

## 1. 前置

- MySQL 8.0.16+（`CHECK` 从这个版本起才真正执行）。实测 `mysql Ver 26.7.0 for macos15.7 on arm64 (Homebrew)`，`SELECT VERSION()` 返回 `26.7.0`。
- 客户端 `mysql` / `mysqladmin`，服务端 `mysqld`，`basedir=/opt/homebrew`。
- 不需要 root、不需要系统级 datadir：脚本自己在仓库内 `.cache/mysql-49-3/` 里 `--initialize-insecure`。

## 2. 跑法

```bash
cd tools/examples/49.3-permission-center/sql/mysql
bash verify.sh                  # 默认 3306
MYSQL_PORT=3307 bash verify.sh  # 3306 被占时换端口；socket 也跟着换
```

脚本做的事（全幂等：先 `DROP DATABASE` 再建）：

1. 若 `mysqladmin ping` 不通，就 `mysqld --initialize-insecure --datadir=<repo>/.cache/mysql-49-3 --basedir=/opt/homebrew`，再 `mysqld --datadir=... --socket=... --port=... --pid-file=... --log-error=...` 后台起库；服务已在跑则复用。
2. `CREATE DATABASE luban493 CHARACTER SET utf8mb4` → 灌 `schema.sql`、`seed.sql`。
3. 跑 `audit.sql` 六项治理查询。
4. 五条非法插入，逐条打印真实错误码。
5. 删一条 `role_permission`，验证 `BEFORE DELETE` 归档触发器。
6. 行数断言（`role_permission=7`、`permission_audit=1`、`dept_closure=11`、`user_role=3`），任一不符退出码 1。
7. 方言探针：`TEXT` 主键、`FILTER`、部分索引、大小写比较、upsert 影响行数。

手动起停：

```bash
R=$PWD/../../../..    # 仓库根
mysqld --datadir=$R/.cache/mysql-49-3 --basedir=/opt/homebrew \
       --socket=$R/.cache/mysql-49-3/mysql-3306.sock --port=3306 \
       --pid-file=$R/.cache/mysql-49-3/mysqld.pid \
       --log-error=$R/.cache/mysql-49-3/mysqld.err --mysqlx=OFF &
mysqladmin --socket=$R/.cache/mysql-49-3/mysql-3306.sock -uroot shutdown
```

## 3. 真实输出（节选，原文）

```text
== mysql --version: mysql  Ver 26.7.0 for macos15.7 on arm64 (Homebrew)
== SELECT VERSION(): 26.7.0
== @@sql_mode: ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION
```

五条非法插入（每条都该失败，全部失败）：

```text
  ✅ uid 为 NULL —— ERROR 1048 (23000) at line 1: Column 'uid' cannot be null
  ✅ role_id 缺失 —— ERROR 1048 (23000) at line 1: Column 'role_id' cannot be null
  ✅ 同一 (uid, role, tenant) 重复授权 —— ERROR 1062 (23000) at line 1: Duplicate entry 'u-alice-manager-t-001' for key 'user_role.PRIMARY'
  ✅ scope 写错（拼成 deptsub） —— ERROR 3819 (HY000) at line 1: Check constraint 'chk_rp_scope' is violated.
  ✅ 未知角色（外键，MySQL 默认就开） —— ERROR 1452 (23000) at line 1: Cannot add or update a child row: a foreign key constraint fails (`luban493`.`user_role`, CONSTRAINT `fk_ur_role` FOREIGN KEY (`role_id`) REFERENCES `role` (`id`))
```

归档触发器（`DELETE FROM role_permission WHERE role_id='manager' AND code='order:refund'` 之后）：

```text
+---------+---------+--------------+-------+--------+----------------------+
| actor   | subject | code         | scope | action | ts                   |
+---------+---------+--------------+-------+--------+----------------------+
| trigger | manager | order:refund | dept  | revoke | 2026-12-10T03:26:19Z |
+---------+---------+--------------+-------+--------+----------------------+
```

行数：

```text
+------+-------+---------+------+
| rp   | audit | closure | ur   |
+------+-------+---------+------+
|    7 |     1 |      11 |    3 |
+------+-------+---------+------+
```

## 4. 与 SQLite 的差异表

每格都是实测值或真实错误码，不是“支持/不支持”。

| 维度 | SQLite（`../schema.sql`，3.43.2） | MySQL（本目录，26.7.0） |
|---|---|---|
| 类型 | `TEXT` / `INTEGER`；`TEXT` 可直接做主键 | `VARCHAR(64)` / `VARCHAR(128)` / `TINYINT` / `INT` / `BIGINT`。`TEXT` 做主键：`ERROR 1170 (42000): BLOB/TEXT column 'code' used in key specification without a key length` |
| 自增 | `INTEGER PRIMARY KEY AUTOINCREMENT`；触发器插入拿到 `id=1` | `BIGINT NOT NULL AUTO_INCREMENT`；触发器插入后 `id=1`，`information_schema.TABLES.AUTO_INCREMENT=2` |
| CHECK 行为 | 一直执行；违反报 `CHECK constraint failed: scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global') (19)` | 8.0.16 起才执行；本机报 `ERROR 3819 (HY000): Check constraint 'chk_rp_scope' is violated.`；8.0.16 之前只解析不执行 |
| 触发器写法 | 内联体：`CREATE TRIGGER ... BEFORE DELETE ON ... BEGIN INSERT ... strftime('%Y-%m-%dT%H:%M:%SZ','now'); END;` | 必须 `FOR EACH ROW` + `BEGIN ... END`；多语句体要给客户端 `DELIMITER $$`；时间用 `DATE_FORMAT(UTC_TIMESTAMP(),'%Y-%m-%dT%H:%i:%sZ')` |
| upsert | `INSERT ... ON CONFLICT ... DO UPDATE`；`changes()` 实测 1 / 1 / 1（新插/值没变/值变了） | `INSERT ... ON DUPLICATE KEY UPDATE`；`ROW_COUNT()` 实测 1（新插）/ 0（值没变）/ 2（值变了） |
| 递归 CTE | `WITH RECURSIVE`；`INSERT INTO ... WITH` 和 `WITH ... INSERT INTO ...` 两种摆法都行（后者实测退出码 0、插入 1 行） | `WITH RECURSIVE`，只认 `INSERT INTO ... WITH ... SELECT`；`WITH ... INSERT` 报 `ERROR 1064 (42000) ... near 'INSERT INTO dept_closure (ancestor,descendant,depth) SELECT * FROM walk'` |
| 外键默认行为 | 默认 **OFF**，必须每条连接 `PRAGMA foreign_keys=ON`；关掉时 `'u-bob','ghost'` 孤儿授权**插入成功** | 默认 **ON**，无表级开关；`SET foreign_key_checks=0` 可按会话关（关掉后孤儿授权同样插入成功）；违反报 `ERROR 1452 (23000)` |
| 字符串比较 | 区分大小写：`SELECT 'Manager'='manager'` → `0` | `utf8mb4_0900_ai_ci` 不区分：→ `1`（`tenant_id`/`role_id` 的大小写不同会被当成同一个键） |
| 部分唯一索引 | 支持 `CREATE UNIQUE INDEX ... WHERE ...` | 不支持；同样的语句报 `ERROR 1064 (42000) ... near 'WHERE expire_at IS NULL'` |
| 聚合 `FILTER` | 支持（3.30+），`COUNT(*) FILTER (WHERE ...)` 可用 | 不支持；`ERROR 1064 (42000) ... near '(WHERE expire_at IS NULL) FROM user_role'`，改 `SUM(expire_at IS NULL)` |

## 5. 已知边界

- 时间列刻意用 `VARCHAR(32)` 存 ISO8601，为的是三种方言输出可以逐字 diff；生产应换 `DATETIME`，代价是默认格式随时区变、跨库比较要显式转换。
- 大小写不敏感是**本机默认 collation** 的结果；`COLLATE utf8mb4_0900_as_cs` 可以改成区分大小写，但已有索引要重建。
- 只验证了单机单实例；主从、`sql_require_primary_key`、`binlog` 打开时的触发器权限（`log_bin_trust_function_creators`）都没测。

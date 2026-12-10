# 49.3 权限中心：MySQL / PostgreSQL 方言验证报告

日期：2026-12-10。机器：macOS arm64（Apple M1），仓库 `/Users/shgopher/Desktop/family/luban`，沙箱 `workspace-write`。
目的：把正文里“未验 MySQL/PostgreSQL 方言”这条边界换掉——不是查文档，是在本机把两种库真起来、真跑约束、真跑触发器。

**一句话结论**：五条非法插入在 MySQL、PostgreSQL 下全部被拦（MySQL 1048/1048/1062/3819/1452，PostgreSQL 23502/23502/23505/23514/23503）；归档触发器两边各产出 1 行内容等价的 `revoke` 审计；六项治理查询在三种方言下结果集完全一致（8 / 2 / 7 / 1 / 0 / 3 行）。差异全部落在写法、错误码和边界行为上，不在数据上。

## 1. 环境与版本（真实串，原文粘贴）

```text
$ mysql --version
mysql  Ver 26.7.0 for macos15.7 on arm64 (Homebrew)

$ mysqld --version
/opt/homebrew/Cellar/mysql/26.7.0_3/bin/mysqld  Ver 26.7.0 for macos15.7 on arm64 (Homebrew)

$ bash verify.sh    # 脚本头部把版本原样打出来
== mysql --version: mysql  Ver 26.7.0 for macos15.7 on arm64 (Homebrew)
== SELECT VERSION(): 26.7.0
== @@sql_mode: ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_IN_DATE,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION

$ docker --version
Docker version 29.9.2, build a82e528

$ docker exec -i pg-49-3 psql -U postgres -d postgres -c "SELECT version();"
 PostgreSQL 16.16 on aarch64-unknown-linux-musl, compiled by gcc (Alpine 15.2.0) 15.2.0, 64-bit

镜像：postgres:16-alpine，Image Id 前缀 sha256:a0aa83bb6b60（本机已缓存，未重新 pull）

$ sqlite3 --version
3.43.2 2023-10-10 13:08:14 1b37c146ee9ebb7acd0160c0ab1fd11017a419fa8a3187386ed8cb32b709aapl (64-bit)（作为对照基线）
```

关于 MySQL 版本号：审计报告说过“26.7 不可核验”。这里**照实记录**本机 `mysqld`/`mysql` 自报的 26.7.0（Homebrew Cellar 路径 `mysql/26.7.0_3`），不改写、不降级成“8.x 假设”。因此本报告里凡是依赖版本的行为（例如 `CHECK` 从 8.0.16 起才执行），我标注为“本机 26.7.0 实测”，没有把 8.0.16 之前的静默行为算作实测。

## 2. 复跑命令

MySQL（datadir 在仓库内，不写 `/opt/homebrew/data`）：

```bash
cd tools/examples/49.3-permission-center/sql/mysql
bash verify.sh                 # 冷启动实测 4.324s：init datadir + 起库 + 建表 + 全部断言
MYSQL_PORT=3307 bash verify.sh # 3306 被占时（实测退出码 0；socket 自动变成 mysql-3307.sock）
```

PostgreSQL（宿主机没有 psql，全部走 `docker exec`）：

```bash
cd tools/examples/49.3-permission-center/sql/postgres
bash verify.sh                 # 每次先 docker rm -f 再 run，容器内 psql 执行
PG_PORT=55433 bash verify.sh
```

两个脚本都幂等：MySQL 先 `DROP DATABASE IF EXISTS luban493`，PostgreSQL 先删容器再 `DROP SCHEMA public CASCADE`。任一断言失败退出码为 1。

冷启动实测（删掉整个 datadir 后）：

```text
== 初始化 datadir: /Users/shgopher/Desktop/family/luban/.cache/mysql-49-3
== 启动 mysqld（port=3306, socket=.../mysql-49-3/mysql-3306.sock, datadir=.../mysql-49-3）
== mysql --version: mysql  Ver 26.7.0 for macos15.7 on arm64 (Homebrew)
...
全部通过
real	0m4.324s
```

## 3. 五条约束：三方言逐条结果

| # | 非法插入 | SQLite 3.43.2 | MySQL 26.7.0 | PostgreSQL 16.16 |
|---|---|---|---|---|
| 1 | `uid` 为 NULL | 拦：`NOT NULL constraint failed: user_role.uid (19)` | **拦**：`ERROR 1048 (23000) at line 1: Column 'uid' cannot be null` | **拦**：`ERROR: 23502: null value in column "uid" of relation "user_role" violates not-null constraint` |
| 2 | `role_id` 缺失 | 拦：`NOT NULL constraint failed: user_role.role_id (19)` | **拦**：`ERROR 1048 (23000) at line 1: Column 'role_id' cannot be null` | **拦**：`ERROR: 23502: null value in column "role_id" of relation "user_role" violates not-null constraint` |
| 3 | 同一 `(uid, role, tenant)` 重复授权 | 拦：`UNIQUE constraint failed: user_role.uid, user_role.role_id, user_role.tenant_id (19)` | **拦**：`ERROR 1062 (23000) at line 1: Duplicate entry 'u-alice-manager-t-001' for key 'user_role.PRIMARY'` | **拦**：`ERROR: 23505: duplicate key value violates unique constraint "user_role_pkey"` |
| 4 | `scope` 拼成 `deptsub` | 拦：`CHECK constraint failed: scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global') (19)` | **拦**：`ERROR 3819 (HY000) at line 1: Check constraint 'chk_rp_scope' is violated.` | **拦**：`ERROR: 23514: new row for relation "role_permission" violates check constraint "chk_rp_scope"` |
| 5 | 未知角色 `ghost`（外键） | 拦，**但仅当 `PRAGMA foreign_keys=ON`**：`FOREIGN KEY constraint failed (19)` | **拦**（默认即开）：``ERROR 1452 (23000) at line 1: Cannot add or update a child row: a foreign key constraint fails (`luban493`.`user_role`, CONSTRAINT `fk_ur_role` FOREIGN KEY (`role_id`) REFERENCES `role` (`id`))`` | **拦**（默认即开）：`ERROR: 23503: insert or update on table "user_role" violates foreign key constraint "fk_ur_role"` |

逐条 yes/no 汇总（yes = 约束生效、该插入被拒绝）：

| 约束 | SQLite | MySQL | PostgreSQL |
|---|---|---|---|
| 1 NOT NULL on `uid` | yes | yes | yes |
| 2 NOT NULL on `role_id` | yes | yes | yes |
| 3 复合主键去重 | yes | yes | yes |
| 4 CHECK on `scope` | yes | yes | yes |
| 5 外键 `role_id` | yes（需 PRAGMA ON；关掉时 no） | yes（默认 ON） | yes（无会话开关） |

第 5 条的“关掉会怎样”，三种库的真实差异：

```text
SQLite:  PRAGMA foreign_keys 默认 OFF；关掉后 'u-bob','ghost' 插入成功 → 孤儿授权
MySQL :  SET foreign_key_checks=0; 之后插入成功（孤儿授权）；默认设置下 1452
         ⚠️ foreign_key_checks=0 时插入成功（孤儿授权）；同一句默认设置下报 1452
PG    :  SET foreign_key_checks=0 → ERROR:  42704: unrecognized configuration parameter "foreign_key_checks"
         只有超级用户能 SET session_replication_role = replica 绕过 FK 触发器：
         · 超级用户才有的 session_replication_role=replica（关掉 FK 触发器）:  插入成功，孤儿授权 = 1
         · 当前用户是超级用户: postgres superuser=true
```

## 4. 归档触发器：两种库各自的实际行

删除语句都是 `DELETE FROM role_permission WHERE role_id='manager' AND code='order:refund';`（种子 8 行 → 7 行）。

MySQL 26.7.0：

```text
+---------+---------+--------------+-------+--------+----------------------+
| actor   | subject | code         | scope | action | ts                   |
+---------+---------+--------------+-------+--------+----------------------+
| trigger | manager | order:refund | dept  | revoke | 2026-12-10T03:26:19Z |
+---------+---------+--------------+-------+--------+----------------------+
```

PostgreSQL 16.16：

```text
  actor  | subject |     code     | scope | action |          ts          
---------+---------+--------------+-------+--------+----------------------
 trigger | manager | order:refund | dept  | revoke | 2026-12-10T03:25:23Z
(1 row)
```

SQLite 3.43.2（基线，取自 `../verify.sh`）：`trigger | manager | order:refund | dept | revoke`，`ts` 由 `strftime('%Y-%m-%dT%H:%M:%SZ','now')` 生成。

三边字段完全一致（`actor=trigger`、`subject=manager`、`code=order:refund`、`scope=dept`、`action=revoke`）；`ts` 只因两次运行相差 56 秒而不同，格式都是 `YYYY-MM-DDTHH:MM:SSZ`，说明三种时间函数（`strftime` / `DATE_FORMAT(UTC_TIMESTAMP())` / `to_char(now() AT TIME ZONE 'utc')`）可以对齐到同一字符串格式。

行数断言（三边一致；下面三行是按各自输出汇总的，不是原文）：

```text
MySQL: rp=7 audit=1 closure=11 ur=3   → ✅ 全部通过
PG   : rp=7 audit=1 closure=11 ur=3   → ✅ 全部通过
SQLite: rp=7 audit=1（closure 单独 COUNT(*) 实测 = 11；见基线库 .cache/tmp/luban-49.3-sqlite.db）
```

## 5. 六项治理查询：结果集一致

| 项 | 返回行数（MySQL / PG / SQLite） | 关键值 |
|---|---|---|
| ① 权限矩阵 | 8 / 8 / 8 | 4 角色 × 5 权限里的 8 条授权 |
| ② 高危动作给了部门级及以上 | 2 / 2 / 2 | `admin user:disable risk=3 tenant`、`manager order:refund risk=2 dept` |
| ③ 90 天未命中 | 7 / 7 / 7 | `hits_90d` 全 0 |
| ④ 永久授权占比 | 1 / 1 / 1 | `forever=3 total=3 pct=100.0` |
| ⑤ 跨租户错配 | 0 / 0 / 0 | 无行 |
| ⑥ d-east 闭包 | 3 / 3 / 3 | `d-east 0`、`d-east-1 1`、`d-east-2 1` |

即：**同样的策略数据，三种库算出的治理指标没有一条不同**。写法上的差异（MySQL 无 `FILTER`、PG 的 `HAVING` 不能用别名）都被吸收在 `audit.sql` 里，不改变结果。

## 6. 最适合写进正文的方言差异事实

1. **`TEXT` 不能当 MySQL 主键**：`CREATE TABLE t (code TEXT NOT NULL PRIMARY KEY)` → `ERROR 1170 (42000): BLOB/TEXT column 'code' used in key specification without a key length`；同样 DDL 在 SQLite 3.43.2 和 PG 16.16 直接成功（PG 临时表实测 `OK rows=1`）。这是 `schema.sql` 里 `TEXT` 全换 `VARCHAR(64)` 的唯一硬理由，不是风格问题。
2. **`CHECK` 的执行起点不同**：MySQL 8.0.16 之前只解析不执行；本机 26.7.0 违反时报 `ERROR 3819 (HY000)`，PG 报 `23514`，SQLite 报 `CHECK constraint failed ... (19)`。也就是说同一份 DDL 在 MySQL 5.7 上会**静默放行** `scope='deptsub'`（按官方文档；本机只有 26.7.0，未能实测，见第 8 节）。
3. **外键默认值相反，且 PG 没有开关**：SQLite 默认 `foreign_key_checks` 等效 OFF（要每条连接 `PRAGMA foreign_keys=ON`），MySQL 默认 ON 但可按会话 `SET foreign_key_checks=0`，PostgreSQL 报 `42704`（无此参数），只能超级用户 `SET session_replication_role=replica` 绕过。同一句孤儿授权插入：SQLite 默认成功、MySQL 默认 `1452`、PG 默认 `23503`。
4. **upsert 的“影响行数”语义三分**：`INSERT ... ON DUPLICATE KEY UPDATE` 在 MySQL 上 `ROW_COUNT()` 实测 **1（新插）/ 0（值没变）/ 2（值变了）**；PG 的 `ON CONFLICT DO UPDATE` 用 `GET DIAGNOSTICS` 拿到的是 **1 / 1 / 1**（只数行、不区分值变没变）；SQLite 的 `changes()` 也是 **1 / 1 / 1**。把 MySQL 的 `affectedRows` 直接当“有没有真的改”用，迁到 PG 会失真。
5. **`WITH` 与 `INSERT` 的位置**：MySQL 只认 `INSERT INTO ... WITH RECURSIVE ... SELECT`，`WITH ... INSERT` 报 `ERROR 1064 (42000) ... near 'INSERT INTO dept_closure ...'`；SQLite 与 PG 两种摆法都收（SQLite 的 `WITH ... INSERT` 实测退出码 0、插入 1 行）。
6. **`HAVING` 能不能引用 SELECT 别名**：`../audit.sql` 的 `HAVING hits_90d = 0` 在 SQLite/MySQL 能跑，PG 报 `ERROR: 42703: column "hits_90d" does not exist`。同一条治理 SQL 从 SQLite 搬到 PG，最容易在这里翻车。
7. **字符串比较默认是否区分大小写**：`SELECT 'Manager'='manager'` 在 MySQL（`utf8mb4_0900_ai_ci`）返回 `1`，在 SQLite 与 PG 返回 `0`/`false`。`role_id` 大小写混写时，MySQL 的复合主键会把 `Manager` 和 `manager` 当同一个键。
8. **部分唯一索引**：`CREATE UNIQUE INDEX ... WHERE expire_at IS NULL` 在 PG（`ux_ur_one_forever`，`pg_indexes` 有完整定义）和 SQLite 可用，MySQL 报 `ERROR 1064 ... near 'WHERE expire_at IS NULL'`；MySQL 只能退化成生成列 + 唯一索引。

## 7. 与 SQLite 输出不一致的地方

只有格式和写法，没有数据差异：

1. **`④ 永久授权` 的 SQL 不同、结果相同**：MySQL 无聚合 `FILTER`（`COUNT(*) FILTER (WHERE ...)` 报 `1064`），改写成 `SUM(expire_at IS NULL)`；三种库都输出 `3 | 3 | 100.0`。
2. **`③` 的 `HAVING` 写法不同、结果相同**：PG 必须重复聚合表达式（`HAVING COALESCE(SUM(h.hits),0)=0`），SQLite/MySQL 用别名 `hits_90d`；三种库都返回 7 行、全 0。
3. **输出表格形态**：SQLite 用 `.mode column`、MySQL 用 `-t` 的 `+---+` ASCII 表、PG 用 psql 的 `|` 对齐。同一份数据肉眼可对，但**不能拿 `diff` 直接比文本**；要比就比 `COUNT(*)` 和行内容。
4. **空结果集的表示**：⑤ 在 SQLite 下只打印表头（无行），PG 打印 `(0 rows)`，MySQL 只打印表头。都是 0 行。
5. **时间戳只差运行时刻**：触发器 `ts` 分别是 `03:26:19Z` / `03:25:23Z`，是两次跑的墙上时间差，不是方言差异；格式已对齐到同一个 `...Z` 串。

## 8. 未验证 / 失败 / 边界（如实标注）

- **MySQL “8.0.16 之前 CHECK 被忽略”**：本机只有 26.7.0，无法实跑旧版本；这条是 MySQL 官方文档陈述，本报告未实测，引用时应写明“文档行为，未在本机验证”。
- **MySQL 打开 binlog 时的触发器创建权限**：本机未开 binlog，`log_bin_trust_function_creators` 场景未测。
- **Docker 拉镜像**：`postgres:16-alpine` 本机已缓存，全程没有 `docker pull`，所以“拉不动/凭据失败”这条路径未覆盖（另见 `docker-pull-troubleshooting` 技能里的已知 macOS Keychain 问题）。
- **`session_replication_role=replica` 的副作用**：它同时关掉其它触发器，本报告只验证了“能插入孤儿授权”这一件事，没有验证它在生产复制场景下的行为。
- **未测**：MySQL 主从/组复制、PG 逻辑复制与 `pg_dump`/`pg_restore` 往返、连接池（`pgbouncer`）、`sql_require_primary_key`、大小写敏感 collation 下的索引重建。
- **失败项**：无。两个 `verify.sh` 均退出码 0，五条约束五条全拦、触发器 1 行、四项行数断言全过。
- MySQL datadir 是本机 Homebrew 26.7.0 初始化的，**换 MySQL 大版本（如 8.0/8.4）必须删掉 `.cache/mysql-49-3/` 重新 `--initialize-insecure`**，不能让新 server 直接开旧 datadir。

## 9. 怎么再起（脚本已停服，datadir 与脚本都保留）

MySQL：

```bash
R=/Users/shgopher/Desktop/family/luban
mysqld --datadir=$R/.cache/mysql-49-3 --basedir=/opt/homebrew \
       --socket=$R/.cache/mysql-49-3/mysql-3306.sock --port=3306 \
       --pid-file=$R/.cache/mysql-49-3/mysqld.pid \
       --log-error=$R/.cache/mysql-49-3/mysqld.err --mysqlx=OFF &
mysqladmin --socket=$R/.cache/mysql-49-3/mysql-3306.sock -uroot ping   # mysqld is alive
mysqladmin --socket=$R/.cache/mysql-49-3/mysql-3306.sock -uroot shutdown
```

或者直接 `bash tools/examples/49.3-permission-center/sql/mysql/verify.sh`，它检测不到服务会自己起。

PostgreSQL：

```bash
docker run --rm -d --name pg-49-3 -e POSTGRES_PASSWORD=luban49 \
  -p 55432:5432 postgres:16-alpine
docker exec -i pg-49-3 psql -U postgres -d postgres -c "SELECT version();"
docker rm -f pg-49-3
```

数据不落盘（`--rm`、无 volume），每次从 `schema.sql` + `seed.sql` 重建。

## 10. 文件清单

```text
sql/mysql/schema.sql      MySQL 方言 DDL：VARCHAR/TINYINT/BIGINT、InnoDB、命名 CHECK/FK、BEFORE DELETE 触发器
sql/mysql/seed.sql        同一份种子数据；闭包表用 INSERT ... WITH RECURSIVE
sql/mysql/audit.sql       六项治理查询（④ 用 SUM 代替 FILTER）
sql/mysql/verify.sh       起库 + 建库 + 六查询 + 五约束 + 触发器 + 行数断言 + 方言探针（幂等）
sql/mysql/README.md       跑法、前置、真实输出、与 SQLite 差异表
sql/postgres/schema.sql   PG 方言 DDL：BIGSERIAL、BOOLEAN、部分唯一索引、触发器函数 + BEFORE DELETE
sql/postgres/seed.sql     同一份种子数据
sql/postgres/audit.sql    六项治理查询（③ 重写 HAVING）
sql/postgres/verify.sh    容器重建 + schema 重置 + 六查询 + 五约束 + 触发器 + 行数断言 + 方言探针（幂等）
sql/postgres/README.md    跑法、前置、真实输出、与 SQLite 差异表
sql/REPORT-dialects.md    本文件
```

未改动：`sql/schema.sql`、`sql/seed.sql`、`sql/audit.sql`、`sql/verify.sh`、`v2/**`、`审计报告/**`。未 `git commit`。

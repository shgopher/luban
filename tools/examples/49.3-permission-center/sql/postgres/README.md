# 49.3 权限中心：PostgreSQL 方言版

[../schema.sql](../schema.sql) 的 PostgreSQL 方言等价物。同一套表、同一套约束、同一份种子数据、同一组治理查询，只换方言写法。**输出都是本机实跑**。

## 1. 前置

- Docker（实测 `Docker version 29.9.2, build a82e528`，Docker Desktop）。
- 镜像 `postgres:16-alpine`（本机已缓存，`docker image inspect` 的 Id 前缀 `sha256:a0aa83bb6b60`）。
- **宿主机没有 `psql`**：本机 `which psql` 为空，所以所有 SQL 都走 `docker exec -i pg-49-3 psql ...`，不在宿主机装客户端。
- 实测版本串：`PostgreSQL 16.16 on aarch64-unknown-linux-musl, compiled by gcc (Alpine 15.2.0) 15.2.0, 64-bit`。

## 2. 跑法

```bash
cd tools/examples/49.3-permission-center/sql/postgres
bash verify.sh                  # 宿主端口 55432
PG_PORT=55433 bash verify.sh    # 端口被占时换一个
```

脚本全幂等：每次 `docker rm -f pg-49-3` 后重新 `docker run --rm -d ...`，再 `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`，最后灌 `schema.sql`、`seed.sql`。等价的手工命令：

```bash
docker rm -f pg-49-3
docker run --rm -d --name pg-49-3 -e POSTGRES_PASSWORD=luban49 \
  -p 55432:5432 postgres:16-alpine
docker exec -i pg-49-3 psql -U postgres -d postgres -c "SELECT version();"
```

跑完清理：`docker rm -f pg-49-3`（容器是 `--rm`，停掉即删；数据不落盘，每次从 schema 重建）。

## 3. 真实输出（节选，原文）

```text
== docker version: Docker version 29.9.2, build a82e528
== image: postgres:16-alpine (sha256:a0aa83bb6b60)
== SELECT version(): PostgreSQL 16.16 on aarch64-unknown-linux-musl, compiled by gcc (Alpine 15.2.0) 15.2.0, 64-bit
```

五条非法插入（每条都该失败，全部失败；`psql` 用 `-v ON_ERROR_STOP=1` 且 `\set VERBOSITY verbose` 才带 SQLSTATE）：

```text
  ✅ uid 为 NULL —— ERROR: 23502: null value in column "uid" of relation "user_role" violates not-null constraint DETAIL: Failing row contains (null, employee, t-001, x, 2026-01-01T00:00:00Z, null).
  ✅ role_id 缺失 —— ERROR: 23502: null value in column "role_id" of relation "user_role" violates not-null constraint DETAIL: Failing row contains (u-bob, null, t-001, x, 2026-01-01T00:00:00Z, null).
  ✅ 同一 (uid, role, tenant) 重复授权 —— ERROR: 23505: duplicate key value violates unique constraint "user_role_pkey" DETAIL: Key (uid, role_id, tenant_id)=(u-alice, manager, t-001) already exists.
  ✅ scope 写错（拼成 deptsub） —— ERROR: 23514: new row for relation "role_permission" violates check constraint "chk_rp_scope" DETAIL: Failing row contains (manager, invoice:read, deptsub).
  ✅ 未知角色（外键，PG 默认就开） —— ERROR: 23503: insert or update on table "user_role" violates foreign key constraint "fk_ur_role" DETAIL: Key (role_id)=(ghost) is not present in table "role".
```

归档触发器（`DELETE FROM role_permission WHERE role_id='manager' AND code='order:refund'` 之后）：

```text
  actor  | subject |     code     | scope | action |          ts          
---------+---------+--------------+-------+--------+----------------------
 trigger | manager | order:refund | dept  | revoke | 2026-12-10T03:25:23Z
(1 row)
```

行数：

```text
 rp | audit | closure | ur 
----+-------+---------+----
  7 |     1 |      11 |  3
(1 row)
```

## 4. 与 SQLite 的差异表

每格都是实测值或真实错误码。

| 维度 | SQLite（`../schema.sql`，3.43.2） | PostgreSQL（本目录，16.16） |
|---|---|---|
| 类型 | `TEXT` / `INTEGER`；布尔用 `INTEGER 0/1` | `TEXT` 直接用，B-tree 无键长限制，`TEXT PRIMARY KEY` 正常（临时表实测 `OK rows=1`，不会出现 MySQL 的 1170）；布尔用真 `BOOLEAN`（`TRUE`/`FALSE`） |
| 自增 | `INTEGER PRIMARY KEY AUTOINCREMENT` | `BIGSERIAL`（序列 + `DEFAULT nextval`）；触发器插入后 `id=1` |
| CHECK 行为 | 一直执行；`CHECK constraint failed: scope IN (...) (19)` | 一直执行；`ERROR: 23514: new row for relation "role_permission" violates check constraint "chk_rp_scope"` |
| 触发器写法 | 内联 `BEGIN ... END`，体内 `strftime(...)` | 两步：`CREATE FUNCTION ... RETURNS trigger ... RETURN OLD` + `CREATE TRIGGER ... FOR EACH ROW EXECUTE FUNCTION ...`；时间 `to_char(now() AT TIME ZONE 'utc', ...)` |
| upsert | `INSERT ... ON CONFLICT DO UPDATE`；`changes()` 1 / 1 / 1 | `INSERT ... ON CONFLICT ... DO UPDATE`；`GET DIAGNOSTICS n = ROW_COUNT` 实测 1 / 1 / 1——**不区分“值是否变化”**，MySQL 同一个语义给 1 / 0 / 2 |
| 递归 CTE | `WITH RECURSIVE`；`INSERT INTO ... WITH`、`WITH ... INSERT` 两种摆法都行 | `WITH RECURSIVE`；两种摆法都行（`WITH ... INSERT` 实测语法通过，只因主键重复报 23505 回滚）；MySQL 只认前一种 |
| 外键默认行为 | 默认 **OFF**，要 `PRAGMA foreign_keys=ON` | 默认且始终 **ON**；没有 `foreign_key_checks`（`ERROR: 42704: unrecognized configuration parameter "foreign_key_checks"`）；超级用户可 `SET session_replication_role=replica` 绕过 FK 触发器（实测插入孤儿授权成功，`rolsuper=true`）；违反报 `23503` |
| `HAVING` 引用 SELECT 别名 | 允许（`../audit.sql` 的 `HAVING hits_90d = 0` 能跑） | 不允许：`ERROR: 42703: column "hits_90d" does not exist`，要重写聚合表达式；MySQL 允许 |
| 部分唯一索引 | 支持 `CREATE UNIQUE INDEX ... WHERE` | 支持；本目录建了 `ux_ur_one_forever ... WHERE (expire_at IS NULL)`（`pg_indexes` 可查到原定义）；MySQL 同语句 1064 |
| 聚合 `FILTER` | 支持 | 支持（`FILTER=3`）；MySQL 1064 |
| 字符串比较 | 区分大小写：`'Manager'='manager'` → `0` | 区分大小写：→ `false`；MySQL → `1` |

## 5. 已知边界

- 容器 `--rm` 且不挂 volume：数据不持久，每次复跑都从 `schema.sql` 重建。生产当然要挂 PGDATA。
- 时间列用 `TEXT` 存 ISO8601，理由同 `../mysql/schema.sql` 顶部；生产换 `timestamptz`。
- `session_replication_role=replica` 是超级用户专用、且会同时关掉其它触发器，不能当常规“关 FK”手段用。
- 只验证了单实例 16.16；逻辑复制、`pg_dump`/`pg_restore` 往返、连接池参数都没测。

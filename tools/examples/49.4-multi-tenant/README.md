# 49.4-multi-tenant：多租户权限模型

[49.4 多租户权限模型](../../../v2/L4-组件与技术/49-身份与访问管理/49.4-多租户权限模型.md) 的配套示例，四层：

| 目录/文件 | 回答什么 | 依赖 |
|---|---|---|
| `principle/` | 租户只从令牌来、请求参数只用于比对，20 行 Go 判定 | 只要 Go |
| `sql/rls.sql` + `sql/verify.sh` | PostgreSQL 16 RLS 的九种姿态：ENABLE 不 FORCE、FORCE、超级用户、`SET` 与 `SET LOCAL`、`WITH CHECK`、`current_setting` 两种写法 | Docker + `postgres:16-alpine` |
| `sql/perf.sql` | RLS 的代价：索引下推、漏 `WHERE` 的 5ms 全表扫、10 万行数据 | 同上 |
| `sql/schema.sql` | 第二种可执行实现：schema-per-tenant 的隔离与串号方式 | 同上 |
| `sql/case.sql` | 开篇的三种越权复现：漏租户拿别人的单、按 `(租户, id)` 查 0 行、列表接口差 1 行 | 同上 |
| `prod/` | 真实 pgx v5.7.2 + pgxpool：`withTenant`、四条失败路径、往返开销 | 同上 + 联网拉 pgx（首次） |

## 跑法

```bash
# 1. RLS 会话记录（九段，含「开着但没生效」的三种姿态）
cd sql && bash verify.sh

# 2. 代价实测（10 万行 / 50 个租户）
docker exec -i pg49-4 psql -U postgres -d tenantdb -f - < sql/perf.sql

# 3. 开篇的三种越权复现 + schema-per-tenant 对照
docker exec -i pg49-4 psql -U postgres -d tenantdb -f - < sql/case.sql
docker exec -i pg49-4 psql -U postgres -d tenantdb -f - < sql/schema.sql

# 4. 生产版（先建库，再跑）
cd prod
docker exec -i pg49-4 psql -U postgres -d tenantdb -f - < setup.sql
go run .
```

容器：`postgres:16-alpine`，端口 `15432`，库 `tenantdb`，账号见 `prod/setup.sql`（`app_tenant` / `tenant_owner`，都不是超级用户）。

## 真实输出

| 文件 | 内容 |
|---|---|
| [sql/REPORT-rls.txt](sql/REPORT-rls.txt) | `verify.sh` 全量输出（PostgreSQL 16.16） |
| [sql/REPORT-perf.txt](sql/REPORT-perf.txt) | 10 万行下的 `EXPLAIN (ANALYZE, BUFFERS)` 与执行时间 |
| [sql/REPORT-schema.txt](sql/REPORT-schema.txt) | schema-per-tenant 的隔离、串号与新增租户成本 |
| [sql/REPORT-case.txt](sql/REPORT-case.txt) | 开篇三种越权的 psql 输出（3 行数据跨 2 个租户） |
| [prod/REPORT-prod.txt](prod/REPORT-prod.txt) | `go run .` 全量输出（Go 1.27.1 / macOS / Apple M1） |

## 关键数字（本机实测）

- RLS 开启后，策略谓词被下推进索引条件：`Index Cond: ((tenant_id = current_setting('app.tenant_id', true)) AND (id = 'o-1999'))`，执行 **0.090 ms**；同等条件下应用层显式写 `tenant_id = 't-017'` 是 **0.079 ms**。**RLS 在这类查询上没有可测的额外开销。**
- 漏掉租户条件、又没开 RLS 时：Seq Scan 10 万行、**5.006 ms**、返回 **50 行**（跨 50 个租户）。
- `withTenant`（BEGIN + `set_config` + 查询 + COMMIT，4 次往返）**≈0.61 ms/次**；单条查询 **≈0.15 ms/次**；差值 **≈0.46 ms/次**（本机回环，4 次采样 606–880 µs，波动约 ±40%）。

## 边界

- 全部在单机 Docker 回环上跑，**没有测跨可用区 RTT、主从切换、连接池在故障时的行为**；跨可用区的差值按 RTT 线性放大，不要拿 0.46 ms 外推。
- 只覆盖 `SELECT/INSERT/UPDATE/DELETE`。`COPY`、逻辑复制、`SECURITY DEFINER` 函数、物化视图刷新这些路径的 RLS 行为没测。
- schema-per-tenant 样例只有 3 个 schema，**不构成 catalog 规模的结论**；租户上千时 `pg_catalog` 的开销见 [65.1 租户隔离模型](../../../v2/L4-组件与技术/65-多租户SaaS/65.1-租户隔离模型.md)（3000 schema / 9000 张表 / 205 MB / 12.9 ms）。
- 没有覆盖 MySQL：它没有 RLS，等价做法只有应用层条件或 schema 拆分。

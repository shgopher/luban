# 49.3-permission-center：策略数据、矩阵与 casbin 判定

[49.3 权限中心与权限矩阵](../../../v2/L4-组件与技术/49-身份与访问管理/49.3-权限中心与权限矩阵.md) 的配套示例，按“原理 → 方言 → 生产 → 边界”分层：

| 目录 | 回答什么 | 依赖 |
|---|---|---|
| `principle/` | 策略数据长什么样、判定怎么写、矩阵与 diff 怎么从同一份数据长出来 | 只要 Go |
| `sql/` | 约束（`NOT NULL` / 复合主键 / `CHECK` / 外键）、删除归档触发器、六项治理查询 | sqlite3 3.43.2 |
| `sql/mysql/` `sql/postgres/` | 同套 DDL 在 MySQL 26.7.0 / PostgreSQL 16.16 上的错误码与语义差异 | mysqld 本机；Docker `postgres:16-alpine` |
| `prod/` | 真实 casbin v2.107.0：判定、热更新失败、`effect` / `matcher` 语义、实测延迟 | 联网拉 casbin（`go get`） |
| `tenants/` | 多租户分片：按租户导出、每租户独立 enforcer、跨租户拒绝、重载隔离 | casbin v2.107.0 |
| `dist/` | 双 PDP + Redis：通知 / 版本轮询 / 全量对账三条链路，含丢通知与坏快照 | redis-server 8.10.2 |
| `iga/` | 真实身份源（Keycloak 25.0.6）组变更 → 授权回收 | Java 21 + Keycloak 25.0.6 |
| `iam-repro/` | iam 47b3fa9 单机全链路复现：发布体、伪造通知、审计先删后写 | MySQL 3308 + Redis 6391 + Mongo 27018 |

## 1. 原理版

```bash
cd principle && go run .
```

输出两份表：矩阵（4 角色 × 5 动作 = 20 格）和 6 行判定用例。再往下是策略 diff：给 `manager` 加一条 `invoice:read / dept`，diff 只打出这一格，方向 `新增`。

边界：`Dept` 与 `DeptSub` 被当成同一档（只比一级，没有查闭包）；判定是 O(策略数 × 角色数) 全表扫描；没有时间和 IP 条件。这三件事分别由 `sql/` 和 `prod/` 补。

## 2. SQL 层

```bash
cd sql
bash export-policy.sh     # 从种子数据导出 casbin 策略，写到 /tmp/49.3-policy.csv
bash verify.sh            # 建库 + 六项治理查询 + 五条约束验证 + 归档触发器
```

`verify.sh` 里刻意演示了一件事：同一条非法插入，`PRAGMA foreign_keys` 关着时成功（孤儿授权），打开时报 `FOREIGN KEY constraint failed`。SQLite 的 PRAGMA 是**按连接**生效、默认 `OFF`，所以脚本每次调用都显式打开。

`audit.sql` 的六项查询：矩阵、高危动作给了部门级及以上、90 天未命中、永久授权占比、跨租户错配、部门闭包。它们是治理指标的计算入口，不是报表。

MySQL / PostgreSQL 方言已在 `sql/mysql/` 与 `sql/postgres/` 实测（2026-12-10）：

```bash
cd sql/mysql && bash verify.sh        # MySQL Ver 26.7.0（datadir 在 .cache/mysql-49-3）
cd sql/postgres && bash verify.sh     # postgres:16-alpine，宿主机无 psql，走 docker exec
```

五条非法插入两边全部拦住（MySQL 1048/1048/1062/3819/1452，PostgreSQL 23502/23502/23505/23514/23503），归档触发器各 1 行，六项查询结果集三方言一致。差异明细（`TEXT` 主键报 `1170`、`FILTER` / 部分索引报 `1064`、`HAVING` 别名在 PG 报 `42703`、upsert 行数 1/0/2、大小写不敏感）见 [sql/REPORT-dialects.md](sql/REPORT-dialects.md)。

## 3. 生产版（casbin v2.107.0）

```bash
cd prod
export GOFLAGS=-mod=mod
go mod init permcenter && go get github.com/casbin/casbin/v2@v2.107.0
go run .
go test -bench . -benchtime=3000x -benchmem -run '^$' .
```

依赖：`github.com/casbin/casbin/v2 v2.107.0`（间接 `govaluate v1.3.0`、`doublestar v4.6.1`）、Go 1.21+。实测环境 Go 1.27.1 / macOS / Apple M1。

`go run .` 依次输出：

1. 四条判定（默认拒绝模型）：`u-alice` 在 `t-001` 有 `order:read`；没有 `invoice:read`；`t-002` 不生效；`u-bob` 无退款权限。
2. 失败路径 A：策略文件追加了一行，未重载时判定仍是旧快照；`LoadPolicy()` 之后才生效。
3. 失败路径 B：`e = !some(where (p.eft == deny))` + `|| r.sub == "root"` 的真实行为——`eve` 对未写进策略的资源默认放行，`root` 被任意一条 deny 全部拒绝；只改 `matcher` 后 root 恢复，`eve` 仍然放行。

`policy.csv` 由 `sql/export-policy.sh` 生成（`manager` 的 `order:refund` 也在里面），`go run .` 的判定用例与正文逐行一致。

延迟（本机回环，非真实网络）：

```text
BenchmarkEnforce-8       	    3000	      3618 ns/op	    1792 B/op	      26 allocs/op
BenchmarkHTTPEnforce-8   	    3000	     70576 ns/op	    9457 B/op	     113 allocs/op
```

3.6µs vs 70.6µs ≈ 19.5 倍。这是**下界**：回环没有真实网络，同可用区再加 0.3–1ms，跨地域更多。改机器、换 casbin 版本、加策略条数都会让数字漂；正文引用的是这一组，复跑对不上时以复跑为准。

没有验证的：分布式缓存一致性、多租户策略分片、真实的监控/告警对接、casbin 在 MySQL adapter 上的行为。

## 4. 边界验证（2026-12-10）

| 目录 | 命令 | 结论 |
|---|---|---|
| `tenants/` | `bash verify.sh` | t-001 11 条 / t-002 8 条，2 个 enforcer，4 条跨租户判定 PASS，只重载 t-002 时 t-001 版本不变 |
| `dist/` | `bash run.sh` | 发布→生效中位 0.943 ms；丢通知后 200 ms 轮询把陈旧压到 79–169 ms；只留对账时 2823.5 ms |
| `iga/` | `bash setup.sh && bash verify.sh` | Keycloak 25.0.6 移出组 → 删 1 条授权 + 1 条 revoke → 判定 true→false；加回恢复 |
| `iam-repro/` | `bash run.sh` | iam 47b3fa9 单机全链路：发布体 signature 为空、伪造通知被接受、审计先删后写 |

详细数字与逐条输出见各自 `REPORT-*.md`。

## 5. 复跑清单

| 命令 | 期望 |
|---|---|
| `cd principle && go run .` | 20 格矩阵 + 6 行用例全 ✅ + 1 行 diff |
| `cd sql && bash verify.sh` | 5 条约束全部报错、1 条孤儿授权演示、归档触发器出现 1 行 `revoke`、最后打印 `全部通过` |
| `cd prod && go run .` | 四个小节输出齐全，`eve` 两条 `true`、`root` 三条 `false` |
| `cd prod && go test -bench .` | 两个 benchmark 通过，数字与正文同一量级 |

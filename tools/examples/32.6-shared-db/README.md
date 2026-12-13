# 32.6 共享数据库反模式：可运行示例

对应正文：[32.6 共享数据库反模式](../../../../v2/L2-架构风格/32-数据模式/32.6-共享数据库反模式.md)。

两个演示用同一组数据：订单 `1001`、买家 `42`、姓名 `林小满`。

## 原理版：扫描跨模块 JOIN + 快照读

```bash
cd principle
go run .            # 输出见 principle/raw.txt
go vet ./...
```

真实回显（`principle/raw.txt`）：

```text
SQL1: orders JOIN users → 跨模块（订单 × 用户）
SQL2: orders JOIN coupons → 跨模块（订单 × 营销）
SQL3: 无 JOIN，可独立执行
快照读: id=1001 buyer_name=林小满
```

把三段 SQL 记在 `map[表]模块` 里就能手算：前两条 JOIN 的右表分别属于「用户」「营销」，与左表「订单」不同模块；第三条只读订单表，无跨模块边。程序只是把这套手算固定下来。

## 生产版：PostgreSQL 16.4 真库

环境：Ubuntu 24.04.1 LTS 主机，Docker 容器 `postgres:16.4`（映射端口 55432），Go 1.24.5；容器里已有数据库 `lab322`。下面只创建 `s326_` 前缀的对象，不删改既有数据。示例密码 `lab326demo` 只用于本实验，不要用于任何真实环境。

```bash
# 1. 建共享库场景（在宿主机执行，docker exec 必须带 -i 才能读 stdin）
docker exec -i luban322-pg psql -U postgres -d lab322 -v ON_ERROR_STOP=1 -f - < production/db-setup.sql

# 2. 再建一个独立库，演示拆库后 JOIN 失效
exists=$(docker exec luban322-pg psql -U postgres -tAc "select 1 from pg_database where datname='lab326_users'" | tr -d '[:space:]')
[ "$exists" = 1 ] || docker exec luban322-pg psql -U postgres -c "CREATE DATABASE lab326_users"
docker exec -i luban322-pg psql -U postgres -d lab326_users -v ON_ERROR_STOP=1 -f - < production/db-setup-separate.sql

# 3. 跑四个模式；依赖已随仓库 vendor，离线可跑
cd production
MODE=shared    PG_DSN='postgres://o326_shared:lab326demo@127.0.0.1:55432/lab322?sslmode=disable'    go run -mod=vendor .
MODE=snapshot  PG_DSN='postgres://o326_limited:lab326demo@127.0.0.1:55432/lab322?sslmode=disable'    go run -mod=vendor .
MODE=limited   PG_DSN='postgres://o326_limited:lab326demo@127.0.0.1:55432/lab322?sslmode=disable'    go run -mod=vendor .
MODE=separate  PG_DSN='postgres://o326_shared:lab326demo@127.0.0.1:55432/lab322?sslmode=disable'    go run -mod=vendor .
go vet -mod=vendor ./...
```

真实回显（`production/raw-production.txt`）：

```text
shared: id=1001 buyer_name=林小满
snapshot: id=1001 buyer_name=林小满
limited: 失败：ERROR: permission denied for schema s326_identity (SQLSTATE 42501)
降级：切 MODE=snapshot，只读订单库里的 buyer_name 快照
separate: 失败：ERROR: cross-database references are not implemented: "lab326_users.s326_identity.users" (SQLSTATE 0A000)
===VET===
VET_OK
```

真库里那条被批评的 JOIN 确实能跑通（`raw/join-raw.txt`）：

```text
  id  |  name
------+--------
 1001 | 林小满
(1 row)
```

结构与权限核对（`raw/evidence-raw.txt`，真实回显）：

```text
 table_schema  | table_name
---------------+------------
 s326_identity | users
 s326_sales    | orders
(2 rows)

 shared_can_read_users | limited_can_read_users
-----------------------+------------------------
 t                     | f
(1 row)
```

四层含义：

1. `shared`：两个 schema 在同一个库里，角色两边都有读权限，跨模块 JOIN 成功——这就是反模式能长期存在的原因。
2. `snapshot`：把买家名写进订单表后，只读订单 schema 的角色也能查到同一个名字，这是可退路径。
3. `limited`：最小权限角色执行同一条 JOIN 被 PostgreSQL 拒绝，错误码 `42501`；切 `MODE=snapshot` 即可降级。
4. `separate`：用户表搬到另一个库后，同一条跨库 JOIN 在解析阶段就失败，错误码 `0A000`。

浮动说明：本例是确定性查询与权限判断，姓名和错误码不会漂；换 PostgreSQL 版本时错误码文案可能变化，以实际回显为准。若容器名、端口或库名不同，按自己的环境替换连接串，但不要复用示例密码。

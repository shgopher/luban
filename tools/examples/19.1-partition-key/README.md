# 19.1 分区键设计 · 示例区

对应正文：[19.1 分区键设计](../../../v2/L1-分布式原理/19-数据分区/19.1-分区键设计.md)

两层演示都在这里，能各自独立跑：

- **原理版** `principle/main.go`：纯 Go、无依赖。同一批 key，五种分区方式（key 数量、长尾请求、40% 热点、加盐拆分、单调 ID 范围写）算出「最大/平均」与「最大分片占比」。`go run .` 即可。
- **生产版** `production/*.sql`：真实 MySQL 8.0.46 分区表。建 16 片 `HASH(user_id)` 表，用 `EXPLAIN` 的 `partitions` 列看「带键打 1 片 / 不带键打 16 片」，用逐片 `COUNT` 看热点落点，外加两条失败路径与可退。

## 环境与前置

- 本机：darwin / Go（版本见 `raw/local-principle.txt` 首行）；远程：Ubuntu 24.04.1 / Docker 29.10.2 / Go 1.24.5 / MySQL 8.0.46。
- 镜像钉死：`mysql:8.0.46`（约 1.1 GB）。
- 生产版容器：`luban191-mysql2`，端口 `13306`，库 `luban191`。**只 CREATE，不 DROP 任何既有对象**；示例脚本只在本库内建表。
- 密码：本轮远程 `MYSQL_ROOT_PASSWORD` 被环境初始化脚本改写（不是脚本里写的值），raw 里记实际连接结果；你在自己环境按实际密码替换 `MYSQL_PWD`。

## 跑法

```bash
# 原理版（本机或远程都能跑，输出逐字一致）
cd principle && go run . && go vet ./...

# 生产版（在远程，容器 luban191-mysql2 已起、端口 13306）
MYSQL_PWD=<PW> mysql -uroot -h127.0.0.1 -P13306 < production/setup.sql
MYSQL_PWD=<PW> mysql -uroot -t -h127.0.0.1 -P13306 < production/queries.sql
# 失败路径与可退：见 production/failures.sql，逐条单独执行（F1 会中断后续语句）
```

生产版关键步骤（脚本内已含）：

1. `setup.sql`：`CREATE DATABASE luban191` + 两张 16 片 HASH 表 + 灌 1600/2000 行（递归 CTE 需 `cte_max_recursion_depth=10000`）。
2. `queries.sql`：Q1 带 `user_id=7` → `partitions=p7`；Q2 按 `amount` → `partitions=p0..p15`；Q3 热点 `p0(hot)=872`，普通片 72~85；Q4 逐片 key 数均匀。
3. `failures.sql`：F1 主键不含分区键 → `ERROR 1503`；F2 低基数 `status`（2 值）→ 16 片里只有 p0/p1 有数据；R1 可退 `ALTER TABLE ... REMOVE PARTITIONING` 数据不丢。

## 真实输出（raw/）

| 文件 | 内容 |
|---|---|
| `local-principle.txt` | 原理版本机 `go run` 输出（5 行） |
| `remote-principle.txt` | 原理版远程 `go run` 输出，与本机逐字一致、`go vet` 无告警 |
| `remote-production.txt` | 生产版 Q1–Q4 + F1 的远程真实回显 |

## 浮动说明与诚实边界

- **版本行为**：MySQL 8.0 的 `EXPLAIN` 默认就输出 `partitions` 列，旧的 `EXPLAIN PARTITIONS` 语法在本机 8.0.46 报 1064；正文与脚本用 8.0 写法。旧版本（5.7）需改回 `EXPLAIN PARTITIONS`，未在本环境验证。
- **热点倍数**：原理版「热点 40%」是纯计算模型（8.22 倍）；生产版 p0 872 行含 `HASH` 碰撞（user_id 为 16 倍数也落 p0），所以是 7 倍而非 8 倍。两组数据各自独立，正文已分别标注口径，不互相套用。
- **information_schema.TABLE_ROWS 是估算值**：Q4 用 `information_schema.PARTITIONS.TABLE_ROWS`（约数）；精确行数用 Q3 的 `SELECT COUNT(*) FROM ... PARTITION(pN)`。表中估算 96/112 行、真实约 100 行。
- **规模**：示例是 1600/2000 行、16 片，演示路由与热点机制；真实分片迁移的完整流程（双写、binlog 追平、校验）未在示例里跑，正文按「未验证 + 缺什么条件」标注。
- **可退**：R1 用 `ALTER TABLE ... REMOVE PARTITIONING`（保留数据、只去分区），比 `DROP` 更安全；本次未删任何对象，容器与库保留供复核。
- **插图**：`assets/four-criteria.svg`、`assets/query-fanout.svg`，正文用相对路径引用；配色米底 `#fcfbf8` + teal `#0f766e` / amber `#b45309` / blue `#1d4ed8`。

## 回到正文

原理版输出与正文手算对账：key 数量最大/平均 1.00、长尾 3.02、40% 热点 8.22、加盐后 2.20、单调写 16.00。生产版与正文对账：`partitions=p7`（1 片）、`p0..p15`（16 片）、`p0(hot)=872`、F1 `ERROR 1503`、可退前后都是 32 行。

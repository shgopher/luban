# 60.4 元数据管理与数据目录 · 示例区

对应正文：[60.4 元数据管理与数据目录](../../../v2/L4-组件与技术/60-数据平台与数仓/60.4-元数据管理与数据目录.md)。

本目录包含原理版（纯 Go、无第三方依赖）与生产版（PostgreSQL 16 + 视图 + 发布门禁）两套可独立运行的演示。两套演示使用同一组口径：7 张表、22 列、4 个基线任务、5 条表级边、`ods_orders.amount` 的 3 个列级下游。

## 目录

```text
60.4-metadata-catalog/
├── data/                       # 原理版输入：PSV（竖线分隔）
│   ├── schema.psv              # 7 张表 22 列
│   ├── catalog.psv             # owner / 分级 / 描述（基线全部齐全）
│   ├── catalog_missing_owner.psv
│   ├── colclass.psv            # 列分级 8 行
│   ├── tasks.psv               # 4 个干净任务（基线）
│   ├── tasks_unresolved.psv    # ads_gmv_daily 改成 CTE，用于失败路径演示
│   └── colmap.psv              # 13 行列映射
├── principle/
│   └── main.go                 # 原理版 Go 程序（86 个非空行，gofmt 干净）
├── production/
│   ├── env.sh                  # 容器 / 库名 / 端口 / 用户等公共变量
│   ├── run.sh                  # 启动容器、等待就绪、建表、导入基线、出报告、过门禁
│   ├── load.sh                 # 单事务 TRUNCATE + \copy 导入 CSV
│   ├── report.sh               # 执行 sql/report.sql
│   ├── gate.sh                 # 查 meta.v_publish_gate，返回 0 / 1
│   ├── stale.sh                # 把采集时间改成 30 小时前（失败路径三）
│   ├── bad_migration.sh        # 单事务删除 dataset.owner（破坏性变更演示）
│   ├── rollback.sh             # 重导基线、出报告、过门禁
│   ├── cleanup.sh              # 删除 luban604-pg 容器
│   ├── sql/schema.sql          # 六张表 + 两个视图（v_publish_gate / v_impact）
│   ├── sql/report.sql          # 覆盖率、表级 / 列级影响面、新鲜度
│   └── data/                   # 生产版 CSV（均带表头）
└── raw/                        # 远程 Ubuntu Docker 的真实回显
```

## 原理版跑法

前置：Go 1.21+（示例在 Go 1.27.1 下验证）；无第三方依赖，不需要 `go.mod`。

```bash
cd principle
gofmt -l .                                    # 无输出
GO111MODULE=off go run main.go ../data tasks.psv
GO111MODULE=off go run main.go ../data tasks_unresolved.psv
```

真实输出见 `raw/principle-base.txt` 与 `raw/principle-unresolved.txt`：

- 基线：表级血缘 5 条；改 `ods_orders` 影响 `3 个下游：dwd_orders → dws_sales → ads_gmv`；改 `ods_orders.amount` 列级影响 `3 个下游：dwd_orders.amount → dws_sales.gmv → ads_gmv.gmv`；解析失败 `无`。
- 失败组：`ads_gmv_daily` 解析失败（`含 WITH/子查询，当前解析器不支持`），表级边 4 条，表级影响面缩成 2 个下游，列级缩成 2 个下游；程序把失败原因单独打印，不猜边。

## 生产版跑法

前置：Linux 或 macOS 上的 Docker（示例在 Ubuntu 24.04.1 LTS + Docker 29.10.2 验证）；首次需拉取 `postgres:16-alpine`。

```bash
cd production
./run.sh                                      # 基线：建容器、导入、报告、门禁 -> PUBLISH OK，退出码 0
```

失败路径与可退命令：

```bash
# 失败路径一：CTE 解析失败 -> unresolved=1，PUBLISH BLOCKED，退出码 1
./load.sh data/datasets.csv data/columns.csv data/tasks_unresolved.csv \
          data/edges_unresolved.csv data/column_edges_unresolved.csv
./report.sh && ./gate.sh; echo "exit=$?"

# 失败路径二：缺 owner -> missing_owner=1，PUBLISH BLOCKED，退出码 1
./load.sh data/datasets_missing_owner.csv data/columns.csv data/tasks.csv \
          data/edges.csv data/column_edges.csv
./report.sh && ./gate.sh; echo "exit=$?"

# 失败路径三：元数据过期 -> stale=1，PUBLISH BLOCKED，退出码 1
./rollback.sh                                 # 先回基线
./stale.sh && ./report.sh && ./gate.sh; echo "exit=$?"

# 可退：重新导入基线并复核
./rollback.sh                                 # gate: missing_owner=0 unresolved=0 stale=0 / PUBLISH OK

# 可退：破坏性变更被事务与依赖拦住
./bad_migration.sh; echo "exit=$?"            # ERROR: cannot drop column owner ...；退出码 1
./gate.sh                                     # 仍为 PUBLISH OK

# 清理
./cleanup.sh                                  # cleaned: luban604-pg removed; left luban604 containers: 0
```

真实回显全部存放在 `raw/`：

| 文件 | 内容 |
|---|---|
| `production-env.txt` | Ubuntu 24.04.1 LTS、内核 6.8.0-48-generic、Docker 29.10.2、PostgreSQL 16.16、Go 1.27.1、两个镜像 digest |
| `production-baseline.txt` / `-report.txt` / `-gate.txt` | 基线：datasets 7，columns 22；5 条表边；影响面 3；owner 7/7、描述 7/7、分级 7/7、列分级 8/22、血缘覆盖 6/7（孤立表 tmp_export）；解析失败无；新鲜度 0.0h OK；门禁全 0 / PUBLISH OK |
| `production-unresolved-report.txt` / `-gate.txt` | CTE 失败：表边 4；影响面 2；列级 2；血缘覆盖 5/7（孤立表 ads_gmv,tmp_export）；解析失败 `ads_gmv_daily: 含 WITH/子查询，当前解析器不支持`；`unresolved=1` / PUBLISH BLOCKED |
| `production-missing-owner-report.txt` / `-gate.txt` | 缺 owner：owner 6/7；`缺 owner：tmp_export`；`missing_owner=1` / PUBLISH BLOCKED |
| `production-stale-report.txt` / `-gate.txt` | 过期：新鲜度 `30.0 小时前采集（阈值 24h） ALERT`；`stale=1` / PUBLISH BLOCKED |
| `production-rollback.txt` | 重导基线后的报告与门禁：全 0 / PUBLISH OK |
| `production-bad-migration.txt` | `ERROR: cannot drop column owner ...` / `DETAIL: view v_publish_gate depends on column owner of table dataset` |
| `production-after-bad-report.txt` / `-gate.txt` | 失败变更后仍为基线报告与 PUBLISH OK |
| `principle-base.txt` / `principle-unresolved.txt` | 原理版两次真实输出（含 `gofmt -l .` 无输出与 Go 版本） |

## 说明与可变项

- 表格数量、列数、owner、覆盖率都由 `data/*.csv` 或 `data/*.psv` 决定，改数据即可重算；正文中的数字均取自上述 `raw/` 文件。
- 新鲜度里的 `0.0 小时前采集` 随执行时刻变化，只保证小于 24h 阈值；`stale.sh` 固定把时间改成 30 小时前，输出稳定为 30.0。
- `run.sh` 端口 55436 只绑定 `127.0.0.1`；容器名固定为 `luban604-pg`，重复运行会先删旧容器。
- PostgreSQL 官方镜像初始化时会先启动临时库再重启，`run.sh` 以连续 3 次 `SELECT 1` 成功作为就绪判据。
- `production/sql/report.sql` 的递归查询与 `schema.sql` 的 `v_impact` 都用路径 / `UNION` 防止环导致死循环。
- DataHub 的 `recipe.yml` 仅作为接入形状保留在正文，需要可用的 DataHub GMS 服务，未在本示例区实跑；本节真实可验链路是 PostgreSQL 16.16 上的 `run.sh` 系列。
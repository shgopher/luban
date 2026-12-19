# 75.8-network：仓网规划与分仓选址示例

[75.8 仓网规划与分仓选址](../../../v2/L4-组件与技术/75-供应链与物流架构/75.8-仓网规划与分仓选址.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库；四件事——枚举 4 个候选仓选 1~3 个共 14 个方案，每方案按距离最近分配并算「仓租 + 干线 + 末端 + 库存持有」总成本与次日达覆盖率，用仓容判可行、取各仓数下最优；三个反例（重复分仓多算需求、同城估覆盖率虚低/乐观、每仓全量铺货库存翻倍）。
- `prod/`：PostgreSQL 16.16 可运行生产版：`city` / `warehouse` / `distance` / `scenario` / `scenario_wh` / `scenario_assign`（主键 `(scenario_id, city)` 保证唯一归属）/ `scenario_metric` / `scenario_stock`；部分唯一索引 `scenario_one_active` 保证同一时刻一个生效场景；函数 `evaluate_scenario`（距离最近分仓、校验城市分全、算四笔成本与覆盖率、仓容硬约束）、`activate_scenario`（三关校验后切换）、`rollback_scenario`（回切旧场景）、`allocate_stock`（`cover` / `full` 两种铺货）、`stock_summary`（库存金额、周转天数、月持有成本）。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/75.8-network` |
| `principle/main.go` | 纯 Go：6 需求城市 12.2 万单/月、4 候选仓、14 方案枚举；3 仓最优 223.80 万元/月、91.8%；2 仓最优 239.00 万元/月、79.5%；1 仓全超容；重复分仓 16.2 vs 12.2；铺货 488 万/15 天 vs 976 万/30 天 |
| `prod/schema.sql` | 8 张表 + 1 张无主键对照表 `assign_draft` + 2 个唯一约束（`scenario_one_active`、`scenario_assign` 主键）+ 5 个函数 |
| `prod/flow.sql` | 8 段流程：种子、S1 单仓超容被拦、S2 两仓评估与生效、S3 三仓最优并生效、回切 S2、重复分仓与缺主键对照、对生效场景改规则/空草稿启用被拦、铺货 `cover` vs `full`、终态总表 |
| `run.sh` | 一键复现：原理版 + `postgres:16-alpine` 跑 schema 与 flow，结束删除容器 `luban758-pg` 与 `/tmp/luban758-gocache` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | 生产版真实回显（含预期拦截的 NOTICE 原文） |

## 跑法

需要 Docker（启动 `luban758-pg`，跑完删除）：

```bash
bash run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过；原理版与生产版逐项一致。

- 枚举：14 个方案（4 选 1、6 选 2、4 选 3）；选 1 仓 4 个方案全部超容（上海仓需 12.2 万 > 仓容 12.0 万），所以「选 1 仓：没有可行方案」。
- 2 仓最优：上海仓 + 成都仓 239.00 万元/月（仓租 50.00 + 干线 88.68 + 末端 90.56 + 持有 9.76），次日达 79.5%；上海仓 + 武汉仓 242.96 万元/月、82.0%。
- 3 仓最优：上海仓 + 武汉仓 + 成都仓 223.80 万元/月（仓租 75.00 + 干线 58.53 + 末端 80.51 + 持有 9.76），次日达 91.8%；比 2 仓省钱 15.20 万元/月。分仓规则：上海、杭州、南京→上海仓，武汉→武汉仓，成都、西安→成都仓（西安 700 公里超线，不算次日达）。
- 反例：同一城市写两条归属 → 汇总需求 16.2 万 vs 真实 12.2 万（多算 4.0 万）；同城仓覆盖只有 6.7 万单 54.9%（按 500 公里线实算 91.8%）。
- 铺货（S2 两仓、备 15 天、客单 80 元）：`cover` 上海仓 50000 件（400.0 万）+ 成都仓 11000 件（88.0 万）= 61000 件、488.0 万元、周转 15.0 天、月持有 9.76 万；`full` 每仓 61000 件 = 122000 件、976.0 万元、周转 30.0 天、月持有 19.52 万。
- 生产版拦截：S1 不可行不能生效（「场景 S1 不可行：上海仓 需 12.2 万 > 仓容 12.0 万」）；重复插入分仓被 `scenario_assign_pkey` 拦；对生效中的 S2 调评估被拦（「场景 S2 正在生效，改规则请新建草稿场景」）；空草稿 S5 启用被拦（「场景 S5 还没评估，不能生效」）。
- 可退：S3 生效后 `rollback_scenario('S2')` 一句切回，S2 `active`、S3 `retired`，规则与指标均保留。
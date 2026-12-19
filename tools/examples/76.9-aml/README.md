# 76.9-aml：反洗钱与监管合规示例

[76.9 反洗钱与监管合规](../../v2/L4-组件与技术/76-金融核心架构/76.9-反洗钱与监管合规.md) 的配套代码：原理版（纯 Go）+ 生产版（PostgreSQL 16.16）。

## 目录

| 文件 | 作用 |
|---|---|
| `go.mod` | 原理版 Go 模块（仅标准库） |
| `principle/main.go` | 原理版：姓名归一化 + 二元组 Dice 相似度筛查（精确阻断 / 相似复核 / PEP 复核）、名单 24 小时过期拒绝、累计监测与报告幂等 |
| `prod/schema.sql` | 名单版本与名单、筛查留痕、交易、可疑案例、大额/可疑报告与事件表；`load_watchlist`/`screen_party`/`submit_txn`/`approve_txn`/`confirm_case`/`file_str` 函数；`aml_case_guard` 与只追加触发器 |
| `prod/seed.sql` | 客户 C001 张伟、C002 李娜、C003 王芳 |
| `prod/flow.sql` | 名单筛查、过期拒绝、T-001~T-007 交易监测、大额/分拆报告、案例确认与 STR 报送、新名单重载、失败路径与回滚 |
| `run.sh` | 一键起 `postgres:16-alpine`（容器名 `luban769-pg`）与 `golang:1.27.1-bookworm`，跑完删容器与 `/tmp/luban769-gocache` |

## 跑法

```bash
cd tools/examples/76.9-aml
bash run.sh
```

需要本机可用的 Docker；`run.sh` 不映射宿主机端口，跑完自动清理。

## 真实输出摘要

原始输出在 `raw/`：`00-env.txt`、`01-principle.txt`（25 行）、`02-prod.txt`（53 行）。

- 名单筛查（`WL-2026-12-18`，阈值 0.80）：`Zhang Wei → BLOCK SAN-001 1.000`、`Mohamed Ali → REVIEW SAN-002 0.947`、`Wei Zhang → REVIEW SAN-001 0.857`、`Li Na → REVIEW PEP-001 1.000`、`Wang Fang → PASS（0.333）`。
- 过期拒绝：名单加载超过 24 小时后筛查报错「禁止自动放行」。
- 交易监测：T-001 命中 `SAN-001` → `BLOCKED`；T-002 0.947 → `PENDING_REVIEW`（复核前已入账 0.00），复核放行 `POSTED 60000.00` 并出大额 `RPT-0001`；C001 五笔 49000.00：第 2 笔累计 98000.00 出 `RPT-0002`（后续幂等），第 3 笔触发分拆开 `CASE-0001 DRAFT`，T-003 重放幂等。
- 案例与报送：`DRAFT` 直接报 STR 被拒；合规官确认 `CONFIRMED` 后 `FILED` 生成 `RPT-0003`（不得告知客户），重报幂等。
- 汇总：`POSTED=6 BLOCKED=1 PENDING_REVIEW=0`、`LTR=2 STR=1`、筛查留痕 7 条（每条带名单版本与分数）、事件 13 条。
- 新名单 `WL-2026-12-19` 加载后，`Wang Fang` 筛查改用新版本。
- 失败路径：`UPDATE aml_case` 从 `FILED` 改回 `DRAFT` 被 `aml_case_guard` 拒；`aml_event` 的 UPDATE/DELETE 被只追加触发器拒。
- 可退：事务内提交 `T-ROLLBACK`（C003→Wang Fang 1000.00），事务内存在 1 条，`ROLLBACK` 后残留 0 条。

输出固定，重复运行一致。
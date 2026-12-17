# 59.5 价值流分析（VSM） · 示例区

对应正文：[59.5 价值流分析（VSM）](../../../v2/L5-工程效能/59-研发效能度量/59.5-价值流分析.md)

## 目录

- `data/transitions.csv`：主数据，20 个需求、194 条状态迁移（8 周，2026-09-07 至 2026-11-01）。
- `data/transitions_bulk.csv`：对照组，同一批需求改成上线后一次性拖拽（每需求 2 行、来源 `manual`）。
- `data/transitions_no_rework.csv`：漏记打回版，删掉 7 个需求共 14 条「测试中 → 开发中」回流迁移。
- `data/gen/main.go`：数据生成器，按固定规则可复现三份 CSV。
- `principle/main.go`：52 行 Go（不含空行），只依赖标准库，算 P50 / P85 / 均值 / 最长、增值 / 等待 / 合计、流动效率、%C/A。
- `production/`：PostgreSQL 16 视图方案，演示口径写进视图、质检、失败路径与可退。
  - `sql/schema.sql`：`transitions` 表、`v_interval`（停留区间）、`v_report`（四行汇总）；`sql/report.sql` 出报告。
  - `sql/view_v1.sql`：基线口径（分析 / 开发中 / 评审中 / 测试中 算增值）；`sql/view_v2_ready.sql`：口径漂移版（把「就绪」也算增值）。
  - `sql/view_broken.sql`：故意少写一个右括号的坏视图；`sql/check_bulk.sql`、`sql/check_rework_gap.sql`：两条质检。
  - `run.sh`、`load.sh`、`report.sh`、`guard.sh`、`swap_view.sh`、`rollback.sh`、`cleanup.sh`：起库 / 导入 / 出报告 / 质检 / 换视图 / 回退 / 清理。
- `raw/`：全部真实回显（远程 Ubuntu 24.04.1 LTS + Docker 29.10.2 + PostgreSQL 16.16 + Go 1.27.1）。

## 怎么跑

原理版（远程 Docker，`golang:1.27.1-bookworm`）：

```bash
cd principle
docker run --rm -v "$PWD/..":/work -v "$PWD/../gocache":/cache -e GOCACHE=/cache \
  -w /work/principle golang:1.27.1-bookworm \
  sh -c 'gofmt -l . ; go version; GO111MODULE=off go run main.go ../data/transitions.csv'
```

换 `../data/transitions_bulk.csv` 或 `../data/transitions_no_rework.csv` 即跑对照组与漏记版。

生产版（Docker，`postgres:16-alpine`，容器 `luban595-pg`）：

```bash
cd production
./run.sh                         # 起库并建表，导入基线 transitions.csv
./report.sh                      # 基线报告
./guard.sh check_bulk.sql        # 质检①：总时长与 manual 来源
./guard.sh check_rework_gap.sql  # 质检②：测试中长停留 vs 复测迁移
./load.sh data/transitions_bulk.csv && ./report.sh && ./guard.sh check_bulk.sql
./load.sh data/transitions_no_rework.csv && ./report.sh && ./guard.sh check_rework_gap.sql
./load.sh data/transitions.csv && ./swap_view.sh view_v2_ready.sql && ./report.sh
./swap_view.sh view_broken.sql || true   # 单事务拦截，旧视图不动
./rollback.sh                         # 回到基线口径与基线数据
./cleanup.sh                          # 只删本轮容器 luban595-pg
```

## 真实输出

| 文件 | 内容 |
|---|---|
| `raw/principle-base.txt` | 基线：20 个需求；P50 9.7 / P85 10.3 / 均值 9.6 / 最长 11.3 天；增值 943h、等待 3651h、合计 4594h（191.4 天）；流动效率 20.5%；%C/A 7/20 = 35% |
| `raw/principle-bulk.txt` | 对照组：P50 0.0 天、增值 2h、合计 2h、流动效率 100.0%、%C/A 0/20 |
| `raw/principle-norework.txt` | 漏记打回：前三个数字不变，%C/A 变 0/20 |
| `raw/production-env.txt` | Ubuntu 24.04.1 LTS / Linux 6.8.0-48-generic / Docker 29.10.2 / PostgreSQL 16.16 / Go 1.27.1 / 镜像 digest |
| `raw/production-baseline.txt` | PostgreSQL 基线报告与原理版逐项一致 |
| `raw/production-baseline-guard.txt` | 基线质检① 0 个 / 0 条；质检② 0 个 / 7 条 |
| `raw/production-bulk.txt` | 批量拖拽：流动效率 100.0%、%C/A 0/20；质检① 20 个 / 40 条 |
| `raw/production-norework.txt` | 漏记打回：%C/A 0/20；质检② 7 个 / 0 条 |
| `raw/production-view-v2.txt` | 口径漂移（就绪算增值）：增值 3134h、等待 1460h、流动效率 68.2%、等待 31.8%、%C/A 35% |
| `raw/production-rollback.txt` | 坏视图被 `psql -1` 拦下（`syntax error at or near "THEN"`，退出码 3），旧视图与报告不变；`rollback.sh` 回到基线 |
| `raw/production-cleanup.txt` | 清理后残留容器 0 |

## 说明

- 数据是按固定规则生成的样例，不是某家公司的实测；目的是让每一个数字都能手算复现。
- 时间戳一律用带时区的 RFC3339 格式（`+08:00`），跨机器比较才不会差 8 小时。
- 换机器 / 换 Docker 版本后报告数字不变；只有镜像 digest、内核版本这类环境信息会变。
- 远程验证完毕后已执行 `cleanup.sh` 并删除远程工作目录，公共镜像未动。

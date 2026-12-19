# 68.7-case：案件调查与申诉工作台

对应正文：[v2/L4-组件与技术/68-风控/68.7-案件调查与申诉工作台.md](../../../v2/L4-组件与技术/68-风控/68.7-案件调查与申诉工作台.md)

两层演示：原理版是纯 Go 标准库的聚合 + 生命周期小程序（6 条线索聚成 4 个案件，再算 SLA 与翻案率）；生产版用 PostgreSQL 16 建六张表，用 `psql` 跑通案件聚合、工作台认领、处置、申诉受理、独立复核、处置回滚与统计，并演示四条失败路径。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：同主体 + 30 分钟窗口聚合线索；C1 走完认领 / 处置 / 申诉 / 复核 / 回滚；固定 `as_of=15:00` 算 SLA 与翻案率 |
| `production/schema.sql` | 生产版表结构：cases / case_signals / decisions / actions / appeals / audit_log，含唯一部分索引与 `ingest_signal` 聚合函数 |
| `production/deploy_check.sh` | 生产版验证脚本：起 PostgreSQL 16、建表、8 节验证、结束自动清理 |
| `raw/00-env.txt` | 实测环境（macOS 15.6 arm64 / Docker 29.9.2 / Go 1.27.1 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod-pg.txt` | 生产版完整回显（含 4 条失败路径） |
| `run.sh` / `teardown.sh` | 一键复跑两层 / 清理残留容器与网络 |

## 原理版（不依赖数据库）

```bash
docker run --rm --network none -v "$PWD":/w -w /w/principle golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

核心读数：

- 6 条线索 → 4 个案件：C1（u1001，3 条，10:00–10:20）、C2（u1002，1 条）、C3（u1003，1 条）、C4（u1001，1 条，11:30，距 C1 创建 90 分钟 > 30 分钟，另开新案）。
- C1 生命周期：10:00 `pending` → 10:10 A 认领（B 再认领失败）→ 10:40 A 处置 2 条 active 动作 → 11:00 申诉 T-1001 → 13:30 B 复核成立、回滚 2 条动作 → `closed`。
- SLA 与统计（`as_of=15:00`）：处理 40m / 4h 达标；申诉 150m / 24h 达标；积压 3、已结案 1、超时 2（66.7%）；翻案率按已结案口径 100.0%，按全部案件口径 25.0%。

## 生产版（PostgreSQL 16.16 + psql）

```bash
cd production
bash deploy_check.sh
```

脚本自动起 `postgres:16-alpine` 容器、执行 `schema.sql`，再按 8 节输出：

1. 版本：`PostgreSQL 16.16 on aarch64-unknown-linux-musl`
2. 案件聚合：`ingest_signal` 5 次调用并入 C1、1 次新开 C4，6 条线索 → 4 个案件（C1=3 条、C2=1、C3=1、C4=1）
3. 工作台认领：A 认领成功（1 行），B 再认领 0 行；`FOR UPDATE SKIP LOCKED` 取到下一个待认领 C2
4. 处置：A 对 C1 作出 `deny`，生成 `freeze_account` / `lower_limit` 两条 `active` 动作
5. 申诉受理：`T-1001` 建单；重复申诉触发 `ERROR: duplicate key value violates unique constraint "appeals_one_open_per_case"`
6. 独立复核：原审核员 A 复核 0 行；B 复核 `upheld`
7. 处置回滚：事务中途 `1/0` 失败后动作仍为 `active=2`；正式事务把 2 条动作改为 `rolled_back`、案件 `closed`；幂等重跑 0 行
8. 统计与 SLA（`as_of=15:00`）：积压 3、已结案 1、超时 2（66.7%）；处理 40 分钟、申诉 150 分钟；翻案率按已结案 100.0%、按全部案件 25.0%；审计日志 5 条

跑完清理：`bash teardown.sh`（`deploy_check.sh` 退出时也会自动删除容器与网络）。

## 浮动说明

所有时间戳与 `as_of` 都写死在脚本里，两次运行的查询结果一致；只有 PostgreSQL 版本字符串与 `raw/00-env.txt` 里的采集时间会随环境变化。
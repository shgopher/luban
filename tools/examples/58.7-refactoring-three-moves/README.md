# 58.7-refactoring-three-moves：重构三式（排期规划器与 SQLite 排期表）

对应节：[58.7 重构三式：有的放矢、合纵连横、运筹帷幄](../../../v2/L5-工程效能/58-架构治理/58.7-重构三式.md)。

两件交付物都在：原理版回答「10 条候选问题怎么筛、怎么分类、怎么切成 ≤ 12 周的阶段」，生产版回答「问题清单怎么多人改、脏数据怎么拦、阶段超 12 周怎么当场报出来、改错或缩小目标时怎么退」。

## 跑法

环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic）+ Docker 29.10.2。

```bash
# 原理版：Go 1.27.1，只用标准库，不需要 go mod
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l .; GO111MODULE=off go run main.go'

# 生产版：构建一个只装 sqlite3 的镜像（Debian 12 自带 sqlite 3.40.1）
cd production
docker build -t luban587-sqlite:3.40.1 .
docker run --rm -v "$PWD":/work -w /work luban587-sqlite:3.40.1 bash run.sh
```

`run.sh` 做四件事：用 `schema.sql` 建表与计划视图 `v_plan` → 用 `seed.sql` 灌入 10 条候选问题 → 跑 `plan.sql` 出阶段计划 → 跑 `checks.sql` 四检查点与 `summary.sql` 汇总。

## 真实输出

完整回显见 `raw/principle.txt`、`raw/production-run.txt`、`raw/production-failures.txt`、`raw/production-rollback.txt`、`raw/production-env.txt`。关键几行：

```
# 原理版 principle/main.go
候选 10 条 → 保留 9 条，打回 1 条: [换一个更漂亮的监控大屏]
阶段 1（7 周，救火）
阶段 2（11 周，优化）
阶段 3（10 周，重构）
阶段 4（8 周，重构）
阶段 5（6 周，重构）
校验：阶段数 5，最长 11 周（上限 12）

# 生产版 run.sh（SQLite 3.40.1）
phases  max_phase_weeks  kept_rows  dropped_rows
------  ---------------  ---------  ------------
5       11               9          1

# 生产版 checks.sql
每阶段有截止日     OK
每阶段 ≤ 12 周     OK
每条有 owner       OK
每阶段有可量化收益 OK
```

## 失败路径

```
# 失败路径一：脏数据被 CHECK 约束拦下
Error: stepping, CHECK constraint failed: impact BETWEEN 1 AND 5 (19)
Error: stepping, CHECK constraint failed: kind IN ('救火','优化','重构') (19)
Error: stepping, CHECK constraint failed: length(owner) > 0 (19)

# 失败路径二：不筛影响面，阶段从 5 个变 6 个（kept 10 / dropped 0）
phases  max_phase_weeks  kept_rows  dropped_rows
6       11               10         0

# 失败路径三：截止日写“以后”被拦；塞一条 30 周的大重构，checks 报阶段 5 超限
Error: stepping, CHECK constraint failed: deadline LIKE '____-__-__' (19)
每阶段 ≤ 12 周     FAIL：阶段 5 超过 12 周
phases  max_phase_weeks
6       30
```

## 可退

```
# 可退一：不做重构，只做救火与优化（status=dropped，不删行）
RF-007|dropped
RF-008|dropped
RF-009|dropped
phases  max_phase_weeks  kept_rows  dropped_rows
2       11               6          1

# 可退二：改坏了，从备份恢复
每阶段 ≤ 12 周     FAIL：阶段 1 超过 12 周
phases  max_phase_weeks  kept_rows  dropped_rows
5       11               9          1
```

## 清理

```bash
rm -rf /root/luban587 /root/luban587.tgz
docker rmi -f luban587-sqlite:3.40.1
```
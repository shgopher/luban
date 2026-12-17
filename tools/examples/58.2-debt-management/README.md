# 58.2-debt-management：技术债管理（还债排序器与 SQLite 账本）

对应节：[58.2 技术债管理](../../../v2/L5-工程效能/58-架构治理/58.2-技术债管理.md)。

两件交付物都在：原理版回答「还债排序怎么算、预算怎么分」，生产版回答「账本怎么落地、脏数据怎么拦、账龄怎么不漂移、改错了怎么退」。

## 跑法

环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic，1 核 2G）+ Docker 29.10.2。

```bash
# 原理版：40 行 Go，只用标准库，不需要 go mod
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go run main.go'

# 生产版：构建一个只装 sqlite3 的镜像（Debian 12 自带 sqlite 3.40.1）
cd production
docker build -t luban582-sqlite:3.40.1 .
docker run --rm -v "$PWD":/work -w /work luban582-sqlite:3.40.1 bash run.sh
```

`run.sh` 做四件事：用 `schema.sql` 建表与视图 → 用 `seed.sql` 入账 6 条债 → 跑 `plan.sql` 出季度排期 → 跑 `summary.sql` 出预算汇总。

## 真实输出

完整回显见 `raw/principle.txt`、`raw/production-run.txt`、`raw/production-failures.txt`、`raw/production-rollback.txt`、`raw/production-env.txt`。关键几行：

```
# 原理版 principle/main.go
支付回调重复扣款           本金  8 月息3.0 分  3.28  本季度还
集成测试 flaky         本金  5 月息2.0 分  2.40  本季度还
配置漂移               本金  3 月息1.5 分  1.88  本季度还
鉴权模型双轨             本金 20 月息4.0 分  1.80  本季度还
缺少 runbook         本金  4 月息1.0 分  0.92  本季度还
单体模块边界混乱           本金 60 月息6.0 分  0.80  下季度再做
预算 40 人日，用掉 40 人日；每季度少损失 34.5 人日，回本约 3.5 个月

# 生产版 plan.sql（SQLite 3.40.1）
DEBT-014  支付回调重复扣款    8.0   3.0  5  18  3.28  本季度还
DEBT-021  集成测试 flaky     5.0   2.0  4  12  2.4   本季度还
DEBT-027  配置漂移           3.0   1.5  3   6  1.88  本季度还
DEBT-009  鉴权模型双轨       20.0  4.0  4  30  1.8   本季度还
DEBT-018  缺少 runbook       4.0   1.0  2  20  0.92  本季度还
DEBT-003  单体模块边界混乱    60.0  6.0  3  40  0.8   下季度再做

# 生产版 summary.sql
spent  saved_quarter  payback_months
40     34.5           3.5
```

## 失败路径

```
# 失败路径一：脏数据被 CHECK 约束拦下
Error: stepping, CHECK constraint failed: principal > 0 (19)
Error: stepping, CHECK constraint failed: exposure BETWEEN 1 AND 5 (19)
Error: stepping, CHECK constraint failed: kind IN ('code','arch','test','ops','doc') (19)

# 失败路径二：账龄手填会停在旧值（现算的账龄会从 18 涨到 24，分数 3.28 → 3.75）
as_of       score
2026-12-17  3.28
2027-06-17  3.75

# 失败路径三：利息填 0 的债排最后（score 0.0），永远轮不上
DEBT-099  利息没量化的债     5.0   0.0  5   6  0.0  下季度再做
```

## 可退

```
# 还完一条：status 置 repaid，不删行（排期汇总从 40 人日 / 34.5 变成 32 人日 / 25.5 人日）
DEBT-014|repaid|2026-12-17
spent  saved_quarter  payback_months
32     25.5           3.8

# 改坏了：从备份恢复
DEBT-009|999.0
DEBT-009|20.0
6
```

## 清理

```bash
rm -rf /root/luban582
docker rmi luban582-sqlite:3.40.1
```
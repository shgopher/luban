# 67.3-recon：对账差异分类与挂账闭环

对应正文：[v2/L4-组件与技术/67-交易与账务/67.3-对账与差异处理.md](../../../v2/L4-组件与技术/67-交易与账务/67.3-对账与差异处理.md)

两层演示：原理版是纯 Go 标准库的 4 笔平台账 vs 5 笔渠道账单手算程序；生产版用 MySQL 8.4.3 + GORM v1.25.12 把差异写进挂账池 `recon_diff`，验证 dry-run、重复对账幂等、跨日时间差核销与账单重复投递被主键拦截。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：4 笔平台账 vs 5 笔渠道账单，输出五类判定与汇总（只用标准库，不连数据库） |
| `production/main.go` | 生产版：连 MySQL 8.4.3，比对后把差异写入 `recon_diff`，写 `recon_run` 留痕；支持 `RECON_DRY_RUN=1` |
| `production/schema.sql` | 建表：`ledger`、`channel_bill`、`recon_diff`（唯一键 `trade_no + diff_type`）、`recon_run` |
| `production/seed_day1.sql` / `seed_day2.sql` | 第一窗口 2026-12-17 的 6 笔数据；次日 `T6` 平台入账（`biz_date=2026-12-18`） |
| `production/go.mod` / `go.sum` | 钉死 GORM v1.25.12、gorm.io/driver/mysql v1.5.7 |
| `run.sh` | 一键复跑：原理版（断网 Docker）→ MySQL 8.4.3 → 生产版九个步骤 |
| `teardown.sh` | 清理本轮容器 `luban673-*`、模块缓存卷与 Go 构建缓存卷（不删共享镜像） |
| `raw/01-remote-docker-run.txt` | 远程 Ubuntu 24.04 Docker 29.10.2 的完整真实输出 |

## 原理版（不依赖数据库）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

核心读数：平=1、长款=1、短款=1、金额不一致=1、状态不一致=1、时间差=1（`T6` 支付时刻 23:59:55，距日切 5s，不挂差异，下一窗口复核）。

## 生产版（MySQL 8.4.3 + Go 1.27.1）

一条命令在装有 Docker 的机器上复跑两层（会创建 `luban673-mysql`、`luban673-go` 两个容器）：

```bash
bash run.sh
```

也可以手工分步执行：

```bash
docker run -d --name luban673-mysql \
  -e MYSQL_ROOT_PASSWORD=recon123 -e MYSQL_DATABASE=ledger \
  -p 127.0.0.1:13306:3306 mysql:8.4.3 \
  --innodb-buffer-pool-size=64M --performance-schema=OFF --innodb-redo-log-capacity=33554432

docker exec -i luban673-mysql mysql -uroot -precon123 ledger < production/schema.sql
docker exec -i luban673-mysql mysql -uroot -precon123 ledger < production/seed_day1.sql

docker run --rm --network host -v "$PWD/production":/w -w /w \
  golang:1.27.1-bookworm sh -c 'cd /w && go run . -window 2026-12-17'
```

关键结果（完整输出见 `raw/01-remote-docker-run.txt`）：

- dry-run：`DRY-RUN：不写库；计划新增挂账 4 条；挂账池当前 OPEN=0 CLOSED=0`，`recon_diff` 仍是 0 行。
- 首次正式跑 2026-12-17：`挂账池：本次新增 4 条，已存在 0 条（OPEN=4 CLOSED=0）`，`T2/T3/T4/T5` 各一条工单，`T6` 归时间差未挂账。
- 同一窗口重复跑：`本次新增 0 条，已存在 4 条`，唯一键 `(trade_no, diff_type)` + `ON DUPLICATE KEY UPDATE` 只刷新 `last_seen`。
- 次日 `T6` 平台入账后跑 2026-12-18：`T6 平：跨日已对平（平台 2026-12-18，渠道 2026-12-17）`，并打印 `时间差核销：上一窗口 2026-12-17 有 1 笔时间差，本窗口已对平`。
- 账单重复投递：直接 `INSERT` 报 `ERROR 1062 (23000) at line 1: Duplicate entry 'T5' for key 'channel_bill.PRIMARY'`；`INSERT IGNORE` 的 `affected_rows=0`，`channel_bill` 仍 5 行。

## 清理

```bash
bash teardown.sh
```
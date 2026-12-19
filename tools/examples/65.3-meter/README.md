# 65.3-meter：计量、配额与计费生产版

[65.3 计费与配额](../../../v2/L4-组件与技术/65-多租户SaaS/65.3-计费与配额.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不依赖数据库和网络，用来把「计量归期」「配额超卖」跑出来。
- `prod/`：PostgreSQL 16 + Redis 7.4.12 的可运行生产版：事件幂等、封账触发器、迟到调整单、三步下钻、反向调整单、Redis Lua 预扣与 fail-closed。
- `collection/`：「收款、催收、发票与税务」一节的附加示例：原理版纯 Go（收款核销、催收分级、发票红冲、税率切换）与 PostgreSQL 16 生产版（含税价分离、回款核销幂等、预收余额、催收停服、发票红冲不改原票）。

## 目录

| 路径 | 内容 |
|---|---|
| `principle/meter/main.go` | 9 条事件流：重复 2、迟到 1、乱序 3；全量重放一致；`event_id` 单键反例少收 58.8% |
| `principle/quota/main.go` | 1000 个并发请求抢 100 个配额：先查后改超卖、CAS 不超卖、预扣不补偿多收 25% |
| `prod/schema.sql` | 表结构、封账触发器 `bill_closed_guard`、`ingest_event` 存储函数 |
| `prod/seed.sql` `close.sql` | 重置账期；2026-11-04 封账 2026-10 并写重算指纹 |
| `prod/events.tsv` | 与原理版同源的事件流；`run.sh` 在事件 6 前执行封账 |
| `prod/summary.sql` `replay.sql` | 账期汇总；全量重放与增量结果比对 |
| `prod/duplicate.sql` `late.sql` `rollback.sql` `explain.sql` | 重复投递与跨租户撞号、封账后直接改数被挡、反向调整单、三步下钻 |
| `prod/quota/main.go` | 纯标准库 RESP 客户端：GET+INCR 超卖、INCR+DECR、Lua 单次往返、幂等释放、fail-closed |
| `run.sh` `teardown.sh` | 一键复现与清理（只清理 `luban653-*` 容器） |
| `collection/principle/main.go` | 纯 Go：p-1 重复回调幂等、多付 100 转预收、逾期 7/14/30 天分 1/2/3 级、红冲重开、税率 6%→13% 切账期 |
| `collection/prod/schema.sql` `flow.sql` | 发票/回款/核销/预收/催收动作表；CHECK `net+tax=total`、每张蓝票只许一张红票部分唯一索引；函数 `issue_invoice`/`apply_payment`/`run_dunning`/`red_flush` |
| `collection/run.sh` | 一键复现 collection 示例（`luban653c-pg`，127.0.0.1:15433，跑完删除） |
| `raw/11-principle-collection.txt` `raw/12-prod-collection.txt` | 收款/催收/发票/税务两层真实回显 |
| `raw/` | 最近一次实跑原始回显（含环境、命令输出；00–10 为 2026-12-18 远程实跑，11–12 为本机 macOS 2026-12-19 实跑） |

## 跑法

原理版（任意有 Go 的机器）：

```bash
go run ./principle/meter
go run ./principle/quota
```

生产版（需要 Docker，会启动 `luban653-pg` 与 `luban653-redis` 两个容器）：

```bash
./run.sh
# 回显写入 raw/00-env.txt … raw/10-prod-redis-down.txt
./teardown.sh
```

「收款、催收、发票与税务」附加示例（需要 Docker，会启动 `luban653c-pg`，端口 127.0.0.1:15433，跑完删除）：

```bash
./collection/run.sh
# 回显写入 raw/11-principle-collection.txt、raw/12-prod-collection.txt
```

`run.sh` 使用的容器：`postgres:16-alpine`（127.0.0.1:15432）、`redis:7.4.12-alpine`（127.0.0.1:16382）；Go 程序在 `golang:1.27.1-bookworm` 中运行，`--network host` 访问宿主机端口。

## 实测结论（2026-12-18，远程 Ubuntu 24.04.1 LTS / 1 核 / 1968 MB / Docker 29.10.2）

环境：`go1.27.1 linux/amd64`、PostgreSQL 16.16、Redis 7.4.12；`gofmt -l principle prod` 无输出、`go vet ./...` 通过（见 `raw/00-env.txt`）。

- 原理版计量：输入 9 条，重复丢弃 2、迟到 1、乱序 3、计入 6；t-001 2026-10=300、2026-11=420、t-002 2026-10=170，迟到补记 +50；全量重放一致 `true`；只按 `event_id` 去重时 t-002 2026-10=70，少收 100（58.8%）。
- 原理版配额：先查后改放行 1000（超卖 900）；CAS 放行 100 拒绝 900；预扣不补偿多收 20（25%），退配额多收 0%。
- 生产版账期：封账后 `UPDATE bill` 被触发器打回 `ERROR: bill 1 is closed...`；迟到调整单幂等（重复写 `rows=0`），净额 350 分；反向调整单 `-50` 后净额回 300 分，原账单 300 分不动；三步下钻可从账单行追到 `e-001/e-002`、价目版本 `price-2026-10-v1` 与调整单 `ADJ-1/ADJ-2`。
- 生产版 Redis：GET+INCR 超卖 900；INCR+DECR 与 Lua 均 100/900 不超卖；20 次失败各重复释放一次，只释放成功 20 次、重复被挡 20 次，最终用量 80；Redis 地址不可达时 `fail-closed` 退出码 1。
- 收款/催收/发票/税务（collection）：p-1 重复回调被忽略，350 元核销 350；t-002 100 元部分核销后 70 元付清；t-003 1300 元核销 1200、预收 100；t-004 逾期 7/14/30 天分 1/2/3 级并在回款后由停服恢复 active；t-005 四轮到 4 级仍停服；发票 FP-2026-11-0001 350=330+20，红冲生成 FP-2026-11-0001-R（-350/-330/-20），重复红冲被拒，重开 FP-2026-11-0006 后净额 350；同一 350 元在 2026 年 6% 税率税额 20，2027-01 13% 税率税额 40、不含税 310。

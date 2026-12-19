# 75.1 生产版：PostgreSQL 16 + Go 做每日补货计划

对应文章：[75.1 供应链计划与库存](../../../../../v2/L4-组件与技术/75-供应链与物流架构/75.1-供应链计划与库存.md)

这一层回答的是「上生产怎么接」：用一张真实的库存表 + 需求表，把
`安全库存 = z × σ × √LT`、`再订货点 s = 均值 × LT + 安全库存` 和
`库存位置 = 在手 + 在途 − 已分配` 落成每天能跑的补货任务，并且把两条会真实出事的失败路径跑给你看。

## 跑法

前置：Linux 或有 Docker Desktop 的机器，本地已有 `postgres:16-alpine` 与 `golang:1.27.1-bookworm` 镜像。

```bash
cd tools/examples/75-scm-models/75.1/production
sh verify.sh
```

脚本会：

1. 建网络 `luban751-net`，起一次性容器 `luban751-pg`（`postgres:16-alpine`，不挂数据卷）；
2. 等 `pg_isready` 通过，打印 `SELECT version()`；
3. 在 `golang:1.27.1-bookworm` 里依次跑 8 个子命令（`setup` → `points` → 正常 `plan` 两天 → 失败路径一 `naive` → 失败路径二 `race naive` → 修复 `race lock` → 可退 `dry-run` → 可退 `switch`）；
4. 结束时删除容器、网络与 Go 缓存卷。

依赖：`github.com/jackc/pgx/v5 v5.7.6`（`go.mod` / `go.sum` 已锁定，`verify.sh` 用 `GOPROXY=https://goproxy.cn,direct`）。

## 8 个子命令对应正文的哪条结论

| 子命令 | 验证什么 | 正文对应 |
|---|---|---|
| `setup` | 建 7 张表；灌入 2 个 SKU × 365 天需求（与原理版同一颗种子 42）、库存与策略 | 「可抄：建表与灌数据」 |
| `points` | 用 SQL 的 `AVG` / `STDDEV_POP` / `sqrt` 算出均值 108.5、标准差 17.8、安全库存 110.0、`s=1629`、`S(7)=2414`、`S(14)=3194`，与原理版逐项对上 | 「对拍：同一组需求，两层同一个数」 |
| `plan 1` / `plan 2` | 第 1 天 SKU-A（1600）与 SKU-B（2000−500=1500）各下 700；第 2 天在途 700 已算进库存位置，两个都跳过 | 「可验：库存位置口径」 |
| `naive 1` / `naive 2` | 失败路径一：只看现存量 → SKU-A 连下 2 张 1400 件（重复下单）；SKU-B 现存量 2000 > 1629 不下单（漏了已分配 500，实际只可卖 1500） | 「失败路径一：只看现存量」 |
| `race naive` | 失败路径二：两个补货 worker 同时读到库存位置 1600 ≤ s → 写出 2 张采购单 | 「失败路径二：先查后写并发」 |
| `race lock` | 修复：事务里先 `SELECT ... FOR UPDATE` 锁住库存行，后到者拿到锁后重查，读到 2300 > 1629 → 跳过；只留 1 张采购单 | 「修复：行锁串行化」 |
| `plan 1 --dry-run` | 可退一：只写 2 条 `suggest` 建议，不落采购单（采购单 0 张） | 「可退：dry-run」 |
| `switch off` → `plan 1` → `switch on` | 可退二：总开关关闭时也只写建议、不落采购单；打开后恢复下单（2 张 / 1400 件） | 「可退：补货总开关」 |

## 数据模型（7 张表）

- `demand_daily(sku, day, qty)`：每个 SKU 每天的实际需求，365 行 / SKU。
- `policy(sku, z, lead_time, order_qty)`：服务水平系数 `z`、提前期 `lead_time`、每次订货量 `order_qty`。
- `stock(sku, on_hand, allocated)`：在手与已分配。
- `inbound(sku, qty, status)`：在途（`status='in_transit'`）。
- `purchase_order(sku, qty, run_no)`：采购单，每次下单写一张。
- `replenish_log(run_no, sku, ip, reorder_point, action, qty)`：每次判断都留痕，`action` 取 `order` / `suggest` / `skip`。
- `replenish_switch(name, enabled)`：补货总开关 `replenish`。

## 真实输出摘要（远程 Ubuntu 24.04.1 + Docker 29.10.2：postgres:16-alpine 16.16 + golang:1.27.1-bookworm linux/amd64，2026-12-18）

> 远程服务器在高峰期曾被并行任务占满，先在本机 Docker 跑通同一份 `verify.sh`（结果逐行一致，见 `raw/verify-local-docker.txt`）；服务器负载回落后又在远程完整跑了一遍，下面是远程回显（`raw/verify.txt`）。

| 验证项 | 真实回显 |
|---|---|
| 版本 | `PostgreSQL 16.16 on aarch64-unknown-linux-musl, compiled by gcc (Alpine 15.2.0) 15.2.0, 64-bit` |
| `setup` | `demand_daily 730 行（2 个 SKU × 365 天），policy 2 行，stock 2 行，switch 1 行` |
| `points` | `SKU-A：均值 108.5 件/天，标准差 17.8 件/天，安全库存 110.0 件，s=1629（S(7)=2414，S(14)=3194）`（SKU-B 同） |
| `plan 1` | SKU-A 1600 ≤ 1629 → 下单 700；SKU-B 1500 ≤ 1629 → 下单 700 |
| `plan 2` | SKU-A 2300 > 1629 → 跳过；SKU-B 2200 > 1629 → 跳过；汇总 2 张 / 1400 件 |
| `naive` | SKU-A 2 张 / 1400 件；SKU-B 0 张；日志 0 条 |
| `race naive` | worker 1、worker 2 都读到 1600 → 各下一单，汇总 2 张 / 1400 件 |
| `race lock` | worker 2 读到 1600 → 下单 700；worker 1 读到 2300 → 跳过；汇总 1 张 / 700 件 |
| `plan --dry-run` | 2 条 suggest，采购单 0 张 / 0 件 |
| `switch off` | 2 条 suggest，采购单 0 张 / 0 件；`switch on` 后 2 张 / 1400 件 |

## 文件

- `main.go`：8 个子命令；表结构与全部 SQL 都在里面。
- `go.mod` / `go.sum`：模块 `luban/75.1/production`，pgx v5.7.6。
- `verify.sh`：一键起 PostgreSQL 容器并跑全部场景。
- `raw/verify.txt`：远程 Ubuntu Docker 的真实完整回显（2026-12-18）；`raw/verify-local-docker.txt` 是本机 Docker 交叉复跑，`raw/principle-remote.txt` 是远程容器里原理版的回显。
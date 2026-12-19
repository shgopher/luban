# 76-fin-models：金融核心的五个模型

[76 金融核心架构](../../../v2/L4-组件与技术/76-金融核心架构/76.1-金融系统全景与账务.md) 各节的配套代码（Go，仅标准库）：

| 子目录 | 对应节 | 跑法 |
|---|---|---|
| `76.0/` | 76 概论（四把尺子：账平、结算、差错、守成） | 原理版 `go run ./76.0`；生产版 `bash 76.0/production/verify.sh` |
| `76.1/` | 76.1 金融系统全景与账务（凭证校验） | `go run ./76.1` |
| `76.2/` | 76.2 交易与清结算（多边净额与头寸检查） | 原理版 `go run ./76.2/principle`；生产版 `bash 76.2/prod/run.sh` |
| `76.3/` | 76.3 对账与差错处理（原理版：逐笔判定与差错凭证） | `go run ./76.3` |
| `76.4/` | 76.4 风控与反欺诈（规则+名单+限额） | `go run ./76.4` |
| `76.5/` | 76.5 合规审计与多活（原理版：哈希链 + RTO/RPO） | 原理版 `go run ./76.5`；生产版 `cd 76.5/pg && bash run_all.sh` |

根目录 `raw-76.N.txt` 是各节原始输出；76.2 另有 `raw-76.2-principle.txt`（原理版）与 `raw-76.2-prod.txt`（生产版）；76.0 另有 `raw-76.0-principle.txt` 与 `raw-76.0-prod.txt`。76.4 的耗时列是单次决策的微秒数，随机器浮动。76.5 的生产版原始输出在 `76.5/pg/raw/`（PostgreSQL 16.16 只追加审计表 + 同步流复制切换）。

## 76.2 生产版：PostgreSQL 16.16 交易受理与清结算

`76.2/prod/` 是 76.2 的生产版配套（独立 Go 模块，依赖 `github.com/lib/pq v1.10.9`）：

| 文件 | 作用 |
|---|---|
| `main.go` | `accept` / `clear` / `settle` / `rollback` / `fund` / `report` 六个子命令 |
| `schema.sql` | 机构头寸、交易、清算批次、净额明细、结算指令、事件表与唯一/非负约束 |
| `demo.sh` | 受理幂等、清算重跑、头寸不足中止、未发送批次回退、调入头寸后结算、不可逆边界 |
| `run.sh` | 创建临时网络与 `postgres:16-alpine`，在 `golang:1.27.1-bookworm` 容器里运行并清理 |

```bash
cd tools/examples/76-fin-models/76.2/prod
bash run.sh
```

完整原始输出见 `raw-76.2-prod.txt`，单节说明见 `76.2/README.md`。

## 76.3 生产版：PostgreSQL 16.16 凭证落库

`76.3/production/` 是 76.3 的生产版配套（独立 Go 模块，依赖 `github.com/lib/pq v1.10.9`）：

| 文件 | 作用 |
|---|---|
| `main.go` | 读取平台账、渠道账单、总分核对表，生成凭证与待核查工单 |
| `schema.sql` | 七张表 + `voucher_entry` 借贷平衡延迟约束触发器 |
| `seed.sql` | P01–P06 与 2001 总分差异 0.01 的种子数据 |
| `run.sh` | 一键跑原理版、dry-run、正式运行、重跑幂等、两条失败路径 |
| `teardown.sh` | 删除 `luban763-pg` 容器 |

在远程 Linux（或本机 Docker）执行：

```bash
cd tools/examples/76-fin-models/76.3/production
bash run.sh
```

本地 macOS 若不能挂载 `/root/go/pkg/mod`，改用命名卷：

```bash
GOMOD_VOL=luban763-gomod GOCACHE_VOL=luban763-gocache bash run.sh
```

完整原始输出见 `raw-76.3.txt`。
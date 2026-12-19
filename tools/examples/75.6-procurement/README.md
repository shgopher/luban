# 75.6-procurement：采购与供应商协同示例

[75.6 采购与供应商协同](../../../v2/L4-组件与技术/75-供应链与物流架构/75.6-采购与供应商协同.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库和网络；算两笔账——供应商季度绩效（按批 OTD 与按件 OTD 的差别、加权评分与分级）和采购单 / 收货单 / 发票的三单匹配（超收容差 2%、单价容差 0.5%、可付金额与挂起差异）。
- `prod/`：PostgreSQL 16.16 的可运行生产版：采购单状态机、收货幂等（`gr` 部分唯一索引 + 函数内先判重）、2% 超收保护、三单匹配函数 `match_invoice`、撤销收货 `void_gr`、重开采购单 `reopen_po`、`receive_guard=enforce|shadow` 影子开关。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/75.6-procurement` |
| `principle/main.go` | 纯 Go：3 家供应商季度绩效（按批 / 按件 OTD、合格率、单价一致率、综合分、等级）+ 4 张采购单的三单匹配 + 只看总金额的反面对照 + 容差边界 |
| `prod/schema.sql` | `procurement_config`、`supplier`、`delivery_batch`、`po`（8 状态 CHECK）、`po_line`、`asn`、`asn_line`、`gr`（部分唯一索引幂等）、`gr_naive`（对照）、`invoice`、`match_result`；视图 `vendor_score`；函数 `receive_goods`、`match_invoice`、`close_po`、`void_gr`、`reopen_po` |
| `prod/flow.sql` | 11 段流程：绩效视图与分级落库、重复收货（naive 翻倍）、超收 1250 被拦、容差内 1224 收货与 duplicate、closed 采购单被拦 + 重开 + 补收 + 撤销、四张发票三单匹配、汇总、已匹配采购单拒撤、shadow 模式、主表终态 |
| `run.sh` | 一键复现：原理版 + `postgres:16-alpine` 跑 schema 与 flow，结束删除容器 `luban756-pg` 与 `/tmp/luban756-gocache` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | 生产版真实回显（含预期报错与 NOTICE 原文） |

## 跑法

需要 Docker（启动 `luban756-pg`，跑完删除）：

```bash
bash run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过；原理版与生产版逐项一致。

- 供应商绩效：S-A 按批 OTD 98.0%、按件 OTD 87.6%（2 批晚到的是 6,200 件大单）→ 综合 92.9 优选；S-B 90.4 合格；S-C 76.5 淘汰观察。评分必须先按件算 OTD 再加权。
- 三单匹配：INV-1001 超收 50 件（4.17% > 2%）→ 挂起，应付 15,300.00、差异 325.00；INV-1002 三单一致 → 通过 6,400.00；INV-1003 单价 2,050 分 vs 合同 2,000 分（+2.5% > 0.5%）→ 挂起，应付 10,000.00、差异 250.00；INV-1004 合格实收 290 < 发票 300 → 挂起，应付 1,450.00、差异 50.00。合计发票 33,775.00、应付 33,150.00、挂起 625.00。
- 失败路径：① 无幂等同一 ASN 重发两次 → 2 行、2,500 件（生产版第二次 `duplicate`）；② 超收 1,250 件被拦「上限 1224（容差 2%）」，对照表照收多付 625.00；③ `closed` 的 PO-1006 收货被拦「状态为 closed，不允许收货」，`reopen_po` 回到 `confirmed` 后可补收，`void_gr` 撤销后回到 `partially_received`；④ 只看总金额 INV-1004 会通过，多付 50.00。
- 可退：已匹配发票的 PO-1002 拒绝撤收货；`receive_guard` 切 `shadow` 后超收只记 NOTICE 不拦，撤销影子收货后 PO-1005 回到 `confirmed`。
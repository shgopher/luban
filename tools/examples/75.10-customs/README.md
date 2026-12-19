# 75.10-customs：跨境物流与关务示例

[75.10 跨境物流与关务](../../../v2/L4-组件与技术/75-供应链与物流架构/75.10-跨境物流与关务.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库；四件事——HS 归类（材质 + 用途 + 优先级：SKU-1001→9617、SKU-1002→7013、SKU-1003→3924）、申报要素校验（净重不符 / 毛重小于净重 / 编码不存在 / 与规则归类不一致四类拦截）、到岸完税价格与税费（CIF = 货值 + 运费 + 保险；关税 = CIF × 关税率；增值税 = (CIF + 关税) × 13%；错归 7323 对照）、贸易术语（FOB / CIF / DDP 卖方承担费用）。
- `prod/`：PostgreSQL 16.16 可运行生产版：`hs_code` / `hs_rule` / `sku` / `trade_term` / `shipment` / `shipment_line`（`CHECK (gross_kg >= net_kg)`）/ `declaration`（主键 `shipment_id` 一票一申报）/ `shipment_event`；函数 `classify_hs`、`declare_shipment(p_shipment, p_strict)`（校验 → 分摊 CIF → 算税 → 落申报 → 状态 `declared`）、`release_shipment`、`cancel_declaration`（作废申报回草稿）、`amend_hs`（仅草稿可改 HS）、`seller_cost`。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/75.10-customs` |
| `principle/main.go` | 纯 Go：HS 规则归类 3 个 SKU；5 票校验（1 通过 4 拦）；EXP-01（CIF 2628.00、关税 315.36、增值税 382.64、合计 3326.00 USD = 23614.60 元）、EXP-02（CIF 1965.00、关税 393.00、增值税 306.54、合计 2664.54 USD = 18918.23 元）；错归 7323 多缴 178.18 USD = 1265.08 元；FOB 0 / CIF 228.00 / DDP 543.36 |
| `prod/schema.sql` | 8 张表 + 6 个函数（含 `p_strict` 开关与 `CHECK (gross_kg >= net_kg)`） |
| `prod/flow.sql` | 8 段流程：种子、HS 归类、申报校验拦截（毛重/净重/归类不一致）、正常申报、错归 7323 对照、已申报不能改 HS → 作废 → 改 → 重报、放行与已清关不能作废、贸易术语与终态日志 |
| `run.sh` | 一键复现：原理版 + `postgres:16-alpine` 跑 schema 与 flow，结束删除容器 `luban7510-pg` 与 `/tmp/luban7510-gocache` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | 生产版真实回显（含预期拦截的 NOTICE 原文） |

## 跑法

需要 Docker（启动 `luban7510-pg`，跑完删除）：

```bash
bash run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过；原理版与生产版逐项一致。

- HS 归类：SKU-1001 不锈钢/真空保温容器 → 9617（12%）；SKU-1002 玻璃/器皿 → 7013（20%）；SKU-1003 塑料/餐厨 → 3924（8%）；增值税均为 13%；反例归到 7323 是 18%，比 9617 多 6 个百分点。
- 申报要素校验：EXP-03 净重 55 kg ≠ 200 × 0.35 = 70 kg 被拦；EXP-04 毛重 40 < 净重 45 被 `CHECK` 拦；EXP-05 HS `1234` 不存在被拦；EXP-06 手工归 `7323` 与规则归类 `9617` 不一致被拦。
- 正常申报：EXP-01 CIF 2628.00（货值 2400 + 运费 220 + 保险 8）→ 关税 315.36、增值税 382.64、合计 3326.00 USD = 23614.60 元；EXP-02 CIF 1965.00 → 关税 393.00、增值税 306.54、合计 2664.54 USD = 18918.23 元。
- 错归对照：关闭归类校验（`p_strict=false`）把保温杯归 7323 → 关税 473.04（多 157.68）、增值税 403.14、合计 3504.18 USD（多 178.18 USD = 1265.08 元）。
- 可退：已申报改 HS 被拦「运单 EXP-01W 状态是 declared，不能直接改 HS，请先作废申报」→ 作废回草稿 → 改 9617 → 重报回到 3326.00 USD；已清关 EXP-01 放行后再作废被拦「状态是 cleared，只有 declared 能作废申报」。
- 贸易术语（EXP-01）：FOB 0.00、CIF 228.00、DDP 543.36 USD，折每件 DDP 比 FOB 多 2.72 USD。
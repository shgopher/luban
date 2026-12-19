# 72.7-localpay：本地支付与跨境结算示例

[72.7 本地支付与跨境结算](../../../v2/L4-组件与技术/72-国际化与多地域/72.7-本地支付与跨境结算.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，把「本地通道选择与费率、通道停用后的路由失败与降级、单笔限额、外币到结算币换汇、幂等创建与回调去重、拒付扣回、通道开关回退」跑一遍。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`pay_channel` 通道表（费率/固定费/限额/启用开关）、`route_channel`、`quote_fee`、`create_intent` 幂等、`pay_callback` 去重与状态机守卫、`chargeback`（唯一 open 索引防重复拒付）、`settlement_batch` 与 `settle_post` 换汇结算、`rollback_settlement` 回滚后重结。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/72.7-localpay` |
| `principle/main.go` | 纯 Go 本地支付演示：iDEAL vs card 费率、BR card 无通道与 pix 兜底、IN UPI 限额与零费率、BRL→USD 换汇、幂等与重复回调、拒付扣回、通道开关可退 |
| `prod/schema.sql` | `pay_channel`（8 条真实本地支付方式样例）、`payment_intent`、`pay_event`、`chargeback`、`settlement_batch`、`settlement_item`；函数 `route_channel`、`quote_fee`、`create_intent`、`pay_callback`、`open_chargeback`、`settle_batch`、`settle_post`、`rollback_settlement`、`set_channel_enabled` |
| `prod/flow.sql` | 11 段流程：NL iDEAL/card 选路、幂等创建、回调去重与越界迁移、BR 无通道与 pix、IN UPI 超限与 ₹500、US 支付与拒付防重、BRL→USD 结算、USD 结算抵扣拒付、回滚重结、通道开关回退、未 captured 拒付被拒 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban727-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（25 行） |
| `raw/02-prod.txt` | 生产版真实回显（90 行，含预期报错与 NOTICE 原文） |

## 跑法

需要 Docker（会启动 `luban727-pg`，端口 127.0.0.1:15427，跑完删除容器和 `/tmp/luban727-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过。

- 通道选择与费率：荷兰 €49.90 走 iDEAL → `nl_ideal` fee=44 分 net=4946 分；走 card → `nl_card_a` fee=95 分 net=4895 分。
- 通道停用与限额：巴西 `card` 报「没有可用通道: BR/card/BRL/12000」，pix 走 `br_pix` fee=119 分 net=11881 分；印度 UPI ₹1500 超单笔上限 100000 派萨被拒，₹500 走 `in_upi` 零费率。
- 换汇：BRL 11881 分按 1 USD=5.432100 BRL 换得 2187 USD 分（$21.87）。
- 幂等与回调：重复 `idem_key` 返回已有支付单；重复回调 evt-2 被忽略；`captured` 收到 `authorized` 越界迁移被拒。
- 拒付与结算：B-USD-001 净额 10745 分（含拒付 13500 抵扣）；回滚后 `reversed`、结算项 0 条，再结 B-USD-002 为 10745 分；同一支付单重复拒付被唯一索引拦下；未 captured 的 `pi-nl-2` 拒付被拒。
- 可退：停用 `nl_card_a` 后 card 自动落 `nl_card_b`（fee=100），恢复后路由回 `nl_card_a`（fee=95）。
- 最终表：5 张支付单（4 张 captured、1 张 created）与 3 个结算批次（B-BRL-001 posted、B-USD-001 reversed、B-USD-002 posted）。
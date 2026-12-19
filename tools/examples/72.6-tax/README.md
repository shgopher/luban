# 72.6-tax：税务与价格合规示例

[72.6 税务与价格合规](../../../v2/L4-组件与技术/72-国际化与多地域/72.6-税务与价格合规.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库和网络；用「含税倒算 / 价外正算 / 税率生效区间 / 行级舍入 / 跨境 B2C 与 B2B reverse charge / 无税率拒绝 / 发票要素校验」七组数字把税务口径跑一遍。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`tax_rate` 带生效区间、版本与防重叠触发器，`invoice` 不可改不可删，`issue_invoice` 幂等并校验必填要素，`red_flush` 红冲重开，`revoke_tax_rate` 撤销未引用版本，`set_tax_mode` 支持 enforce→shadow 影子模式回退。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/72.6-tax` |
| `principle/main.go` | 纯 Go 税务口径演示：含税倒算、价外税、JP 8%→10% 与 DE 2020 临时 16% 的版本切换、按行舍入 vs 合计舍入、FR B2C 20% 与 B2B reverse charge、无税率拒绝、发票要素校验 |
| `prod/schema.sql` | `tax_config`、`tax_rate`（生效区间 + `tax_rate_no_overlap` 防重叠触发器 + 引用后不可撤销）、`invoice`（`invoice_immutable` 不可改不可删触发器）；函数 `compute_tax`、`issue_invoice`、`red_flush`、`revoke_tax_rate`、`set_tax_mode` |
| `prod/flow.sql` | 税率初始数据 9 行，13 段流程：含税/价外计算、JP/DE 版本切换、分币舍入差 1 分、开票幂等、DE/FR 开票、无税率与缺要素报错、发票不可改、红冲与重复红冲被拒、重开新票、撤销与已引用拒撤、区间重叠被拒、shadow 影子开票 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban726-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（26 行） |
| `raw/02-prod.txt` | 生产版真实回显（75 行，含预期报错与 NOTICE 原文） |

## 跑法

需要 Docker（会启动 `luban726-pg`，端口 127.0.0.1:15426，跑完删除容器和 `/tmp/luban726-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过。

- 含税倒算：德国 19.99 EUR（19% VAT）→ net=1680 分、tax=319 分、gross=1999 分。
- 价外税正算：美国加州 100.00 USD（8.25% sales tax）→ net=10000 + tax=825 = gross=10825 分。
- 税率版本：日本 2019-09-30 用 8%（tax=74）→ 2019-10-01 用 10%（tax=91）；德国 2020-08-01 用临时 16%（tax=1600、gross=11600），2021-01-01 回到 19%（1900/11900）。
- 分币舍入：3 行各 33.33 EUR 按行舍 tax=633×3=1899，按合计舍=1900，差 1 分；生产版发票按行算，合计=各行之和。
- 跨境：法国 B2C 20% → net=1666 + tax=333；B2B 有 FR 税号走 reverse charge → tax=0。
- 失败路径：无税率 `XX/standard/2026-12-19` 被拒；缺买方名称、reverse charge 缺税号被拒；已开票 UPDATE/DELETE 被触发器拦下；重复红冲被拒。
- 可退：错误发布 SG 99% 在引用前可撤销回 9%；DE 19% 已被 1 张发票引用拒撤；DE 区间重叠版本被拒；enforce→shadow 后无税率不再拦开票，落 `INV-XX-0002` 按 0 税率待补。
- 最终发票表 6 行：原票 `INV-DE-0001`（red_flushed）、重开 `INV-DE-0001-N`、红冲 `INV-DE-0001-R`（-1680/-319/-1999）、`INV-FR-0001`、`INV-FR-0002`、`INV-XX-0002`。
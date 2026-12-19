# 72.2-calendar：节假日日历、周起始与财年示例

[72.2 多时区处理](../../../v2/L4-组件与技术/72-国际化与多地域/72.2-多时区处理.md) 增补小节「节假日日历、周起始与财年」的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库和网络；用「工作日加法 / 周起始 / 财年 / 月末 clamp」四组日期把业务日历口径跑一遍。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`holiday`、`week_rule`、`fiscal_calendar` 三张规则表，函数 `is_business_day`、`add_business_days`、`week_start_of`、`fiscal_year_of`、`add_months_clamped`。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/72.2-calendar` |
| `principle/main.go` | 纯 Go 演示：DE 2026-12-23 +3 工作日跳过圣诞/节礼日与周末得 2026-12-29（对照不跳节假日 2026-12-28）、US 周日起 vs DE 周一起、US FY2027 / JP FY2026 / DE CY2026、1-31 +1 月 clamp 2026-02-28 vs Go `AddDate` 溢出 2026-03-03、闰年 2024-02-29 |
| `prod/schema.sql` | 规则表 `holiday`（地区 + 日期主键）、`week_rule`（周起始）、`fiscal_calendar`（起始月 + 偏移 + CY/FY）；函数 `is_business_day`、`add_business_days`（负工作日报错）、`week_start_of`（未知地区报错）、`fiscal_year_of`、`add_months_clamped` |
| `prod/flow.sql` | 6 段流程：DE 工作日加法、节日当天与周末判定、US/DE/CN 周起始、US/JP/DE 财年（含 2026-03-31 边界）、1 月 31 日 +1 月与闰年、负工作日/未知地区报错、规则表内容 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban722c-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（13 行） |
| `raw/02-prod.txt` | 生产版真实回显（42 行，含预期报错原文） |

## 跑法

需要 Docker（会启动 `luban722c-pg`，端口 127.0.0.1:15422，跑完删除容器和 `/tmp/luban722c-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16。

- 工作日：DE 2026-12-23 起 +3 工作日 → 2026-12-29（跳过 12-25 圣诞、12-26 节礼日与周末）；对照只跳周末为 2026-12-28。2026-12-25/12-26 判定为非工作日，12-28 为工作日。
- 周起始：2026-12-19（周六）在 US（周日起）属于 2026-12-13 那周，在 DE/CN（周一起）属于 2026-12-14 那周。
- 财年：2026-12-19 在 US 为 FY2027、JP 为 FY2026、DE 为 CY2026；US 2026-03-31 归 FY2026、JP 2026-03-31 归 FY2025（财年末边界）。
- 月末对齐：2026-01-31 +1 月 clamp 得 2026-02-28，Go `AddDate` 原生溢出为 2026-03-03；闰年 2024-01-31 +1 月得 2024-02-29。
- 失败路径：负数工作日 `-1` 报 `只支持非负工作日数`，未知地区 `XX` 报 `未知地区`。
# 72.8-regionlaw：区域内容与法律合规示例

[72.8 区域内容与法律合规](../../../v2/L4-组件与技术/72-国际化与多地域/72.8-区域内容与法律合规.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，把「法域 + 内容标签 + 年龄 + 同意」的准入判定（含制裁、区域禁投、未成年人年龄门槛与家长同意、数据本地化未 adequacy 需同意）和「下架工单状态机、SLA 超时、observe 开关」跑一遍。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`sanction_list`、`region_content_block`、`age_rule`、`adequacy_region`、`content_item`、`content_restriction`、`takedown_transition`（合法迁移表）、`takedown_ticket` 带 `takedown_guard` 触发器、`audit_log`（append-only 证据链）；函数 `evaluate_access`、`open_takedown`、`move_takedown`、`overdue_tickets`、`set_policy_mode`。

> 名单与地区代码为虚构示例，真实上线必须以官方制裁/管制清单为准并保留版本号。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/72.8-regionlaw` |
| `principle/main.go` | 纯 Go 合规演示：6 类准入判定 9 个用例、下架工单 收到→核验→存证→限制→通知→申诉→恢复、非法迁移被拒、SLA 超时、observe 只记不拦 |
| `prod/schema.sql` | 上述 9 张表与 5 个函数；`takedown_guard` 触发器拦截非法状态迁移，`move_takedown` 在 restrict 时写入 `content_restriction`、restore 时解除，并记 `audit_log` |
| `prod/flow.sql` | 7 段流程：9 个准入用例、24h 内下架完整时间线（含限制期间拦截）、restricted 越界回 validated 被拒、申诉复核恢复、SLA 超时 24.00h、enforce→observe 回退、审计日志 10 条与最终工单表 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban728-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（28 行） |
| `raw/02-prod.txt` | 生产版真实回显（54 行，含预期报错原文） |

## 跑法

需要 Docker（会启动 `luban728-pg`，端口 127.0.0.1:15428，跑完删除容器和 `/tmp/luban728-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过。

- 准入判定 9 个用例：C-100 德国 15 岁拒 `minor_age:16`、17 岁放行；C-200 在 US-UT 拒 `region_block:gambling`、US-NY 放行；C-300 在制裁区 SAN-01 拒 `sanctions:SAN-01`；C-400（personal）在 US 无同意拒 `data_localization`、有同意放行；C-500 在美国 11 岁无家长同意拒 `minor_age:13`、有家长同意放行。
- 下架时间线：TK-001 于 2026-12-18 10:00 收到、due 12-19 10:00；1h 内 validate、2h 存证（sha256:ab12cd34）、16:00 restrict、16:05 notify；限制期间 C-600/DE 判定 `deny (takedown:TK-001)`；12-19 经 appeal → start_review → restore 恢复，判定回到 `allow`。
- 非法迁移：notified 上执行 validated 被触发器拒「非法下架状态迁移: notified -> validated」；restore 后 `content_restriction` 解除。
- SLA：TK-002 停在 validated 到 2026-12-19 10:00 超时，12-20 10:00 检查回显 `overdue 24.00` 小时。
- 可退开关：`set_policy_mode('observe')` 后 C-100/DE 15 岁返回 `allow | observe: would deny (minor_age:16) | v3`；切回 enforce 恢复 `deny | minor_age:16`。
- 证据链：`audit_log` 共 10 条（TK-001 8 条 + TK-002 2 条）；最终工单表 TK-001=restored、TK-002=validated。
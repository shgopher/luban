# 74.8-ad-console：投放平台与广告主控制台

[74.8 投放平台与广告主控制台](../../../v2/L4-组件与技术/74-广告与营销架构/74.8-投放平台与广告主控制台.md) 的配套示例：账户 → 计划 → 单元三层预算约束、角色/代理商权限、批量提价幂等、乐观锁版本、预算变更审批与改价回滚。原理版纯 Go，生产版 PostgreSQL 16.16。

| 文件 | 说明 |
|---|---|
| `principle/main.go` | A1 日预算 1000 万分；camp1 500 万 + camp2 400 万；g1/g2/g3；批量提价批次 B-9001；重放幂等；乐观锁冲突；代理商/只读拒绝；+25% 预算变更审批；驳回；回滚 g1 提价 |
| `prod/schema.sql` | `advertiser`/`campaign`/`ad_group`/`operator`/`agency_binding`/`change_log`/`approval_request`；触发器 `check_budget_tree` 守三层预算；唯一索引防同批次重复记账；函数 `assert_write`/`update_bid`/`batch_raise_bid`/`request_budget_change`/`decide_budget`/`revert_change` |
| `prod/flow.sql` | 新建 camp3 超账户预算被拒；单元超计划预算被拒；批量提价 g1/g2 成功、g3 超上限 500 失败；批次重放 duplicate_skipped；两位运营基于 v2 冲突；代理商/只读被拒；REQ-1 +25% 非 owner 审批被拒→owner 通过；+30% 审批撞层级约束 1150 万 > 1000 万；+24% 被驳回；回滚 g1 与重复回滚被拒 |
| `run.sh` | 一键复现：Docker 内 Go 回归，起一次性 `luban748-pg`（127.0.0.1:15478），跑完删除容器与 Go 缓存 |
| `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-prod.txt` | 环境、原理版、生产版真实回显 |

## 跑法

```bash
bash run.sh
```

真实回显要点：生产版触发器报「计划日预算之和 11000000 分超过账户日预算 10000000 分」「单元日预算之和 7000000 分超过计划日预算 5000000 分」；批量提价 `g1|ok v2 bid=220`、`g2|ok v2 bid=330`、`g3|失败: g3 出价 528 分超过上限 500 分`，重放 g1/g2 返回 `duplicate_skipped`；第二位改价报「g1 版本冲突: 期望 v2，当前 v3」；REQ-1 通过后 camp2 为 5000000 分 v2，REQ-2 审批时触发层级约束保持 pending，REQ-3 被驳回；回滚 #1 后 g1 bid=200 v4，再次回滚报「变更记录 #1 已经回滚过」。
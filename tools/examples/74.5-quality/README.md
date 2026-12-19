# 74.5-quality：广告质量与用户体验（74.5 增补小节配套示例）

[74.5 预算频控与效果衡量 · 广告质量与用户体验](../../../v2/L4-组件与技术/74-广告与营销架构/74.5-预算频控与效果衡量.md) 增补小节的配套示例：信息流广告密度上限与 enforce/shadow/off 开关、质量分（CTR 比值/落地页体验/相关性）、负反馈一票暂停、连续低分暂停与整改恢复。原理版纯 Go，生产版 PostgreSQL 16.16。

| 文件 | 说明 |
|---|---|
| `principle/main.go` | 默认 enforce 密度 25%；10 条内容 3 条广告丢弃 1 条；切 shadow 只记录、off 不检查、未知模式被拒；ad1 Q=0.80 normal、ad2 Q=0.57 低分限流、ad3 Q=0.90 但负反馈 6% 暂停；ad2 连续第 3 天低分暂停；整改后 ad2 Q=0.73、ad3 Q=0.88 均恢复 normal |
| `prod/schema.sql` | `feed_policy`（模式/密度上限/质量阈值/连续低分天数/负反馈暂停阈值）、`ad_quality_daily`、`ad_quality_state`；函数 `set_policy_mode`/`check_density`/`recompute_quality` |
| `prod/flow.sql` | 密度检查 10/3 → 2/1；shadow 放行 3 条并提示本应丢 1 条；off 放行 3 条；bogus 模式被拒；2026-12-01 ad1 normal / ad2 throttled / ad3 paused（负反馈）；ad2 12-02、12-03 连续低分后 paused；12-04 ad2 0.73、ad3 0.88 恢复 normal；边界 20 条内容 5 条广告密度 25% 放行 |
| `run.sh` | 一键复现：Docker 内 Go 回归，起一次性 `luban745q-pg`（127.0.0.1:15481），跑完删除容器与 Go 缓存 |
| `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-prod.txt` | 环境、原理版、生产版真实回显 |

## 跑法

```bash
bash run.sh
```

真实回显要点：生产版 `check_density(10,3)` 返回 `2|1|enforce:丢弃 1 条（密度 30% > 25%，上限 2 条）`；shadow 返回 `3|0|shadow:放行 3 条，本应丢弃 1 条（密度 30% > 25%，上限 2 条）`；`recompute_quality('ad2','2026-12-01',0.45,0.65,0.65,2.0)` 输出 `2026-12-01 ad2 Q=0.57 → throttled（低分限流 50%，low_days=1）`，12-03 变 `paused（连续 3 天低分，low_days=3）`；ad3 在 12-01 `Q=0.90 → paused（负反馈率 6.0% > 5.0%）`；12-04 ad2 0.73、ad3 0.88 恢复 normal。
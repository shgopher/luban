# 74.7-creative-audit：创意、素材与广告审核状态机

[74.7 创意、素材与广告审核](../../../v2/L4-组件与技术/74-广告与营销架构/74.7-创意、素材与广告审核.md) 的配套示例：原理版纯 Go，生产版 PostgreSQL 16.16（触发器冻结已审版本、部分唯一索引防素材复用、审核流水表）。

| 文件 | 说明 |
|---|---|
| `principle/main.go` | 创意版本状态机：机审（尺寸/时长/敏感词/落地页域名/行业资质）→ 人工审核 → active 切换与 superseded；素材复用拦截；回滚到已通过版本；违规暂停与申诉恢复 |
| `prod/schema.sql` | `landing_allowlist`、`required_cert`、`qualification`、`creative`、`creative_version`、`audit_log`；部分唯一索引 `creative_asset_inflight(asset_sha256) WHERE state <> 'rejected'`；触发器 `creative_version_immutable`；函数 `submit_version`/`machine_audit`/`manual_audit`/`rollback_creative`/`set_creative_state` |
| `prod/flow.sql` | C-1001 v1 通过 → 改已审文案被拒 → v2 敏感词被驳 → 对 rejected 做人工审核被拒 → v3 通过且 v1 superseded → C-1002 复用素材被拒 → 医疗无资质被拒、补资质后通过 → 回滚 v1 成功、回滚 rejected v2 被拒 → 暂停又恢复 |
| `run.sh` | 一键复现：Docker 内 Go 回归，起一次性 `luban747-pg`（127.0.0.1:15477），跑完删除容器与 Go 缓存 |
| `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-prod.txt` | 环境、原理版、生产版真实回显 |

## 跑法

```bash
bash run.sh
```

真实回显要点：原理版 C-1001 v1 通过 active=v1；v2 文案「全网最好用的手机」机审 rejected 敏感词[最好]，人工审核被拒「只有 machine_pass 可进入人工审核」；v3 通过后 v1 变 superseded、active=v3；C-1002 复用素材 rejected；医疗行业 v2 缺「医疗广告审查证明」被拒，补资质后 v3 通过；回滚 v1 成功、回滚 rejected v2 被拒；违规 paused → 申诉 running。生产版触发器直接拒绝 `UPDATE` 已通过 v1 文案（「已审过版本内容不可改: C-1001 v1」），素材 sha 复用被拒（`sha=a1f3c9e2 已被其他版本使用`），审核流水 `audit_log` 共 16 条。
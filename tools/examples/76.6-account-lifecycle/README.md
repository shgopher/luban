# 76.6-account-lifecycle：客户与账户生命周期示例

[76.6 客户与账户生命周期](../../v2/L4-组件与技术/76-金融核心架构/76.6-客户与账户生命周期.md) 的配套代码：原理版（纯 Go）+ 生产版（PostgreSQL 16.16）。

## 目录

| 文件 | 作用 |
|---|---|
| `go.mod` | 原理版 Go 模块（仅标准库） |
| `principle/main.go` | 原理版：4 个账户、25 条台账事件，五态状态机与四道门锁的手算展开 |
| `prod/schema.sql` | 5 张表 + `apply_account`/`activate_account`/`change_phone`/`debit_account`/`credit_account`/`freeze_account`/`unfreeze_account`/`sleep_account`/`wake_account`/`close_account` 函数、状态守卫 `account_state_guard`、只追加触发器 |
| `prod/seed.sql` | 客户与初始数据（C001 等） |
| `prod/flow.sql` | 开户幂等、KYC 激活、冷静期限额、冻结、销户、休眠与唤醒、失败路径、事务回滚 |
| `run.sh` | 一键起 `postgres:16-alpine`（容器名 `luban766-pg`）与 `golang:1.27.1-bookworm` 跑原理版与生产版，跑完删容器与 `/tmp/luban766-gocache` |

## 跑法

```bash
cd tools/examples/76.6-account-lifecycle
bash run.sh
```

需要本机可用的 Docker；`run.sh` 不映射宿主机端口，跑完自动清理 `luban766-pg` 与临时缓存。

## 真实输出摘要

原始输出在 `raw/`：`00-env.txt`（环境）、`01-principle.txt`（原理版 77 行）、`02-prod.txt`（生产版 79 行）。

- 开户：`open-001` 重放幂等；同证件 `DUPLICATE_ID` 被拒；`KYC=INIT` 激活被拒；KYC=VERIFIED 后 `PENDING → ACTIVE`（L2 单笔 50000.00 / 日 200000.00）。
- 信息变更：验证码错误被拒；改手机号进入 24h 冷静期，6000.00 超单笔 5000.00 被拒，冷静期后 6000.00 放行。
- 冻结与休眠：冻结/休眠状态出账被拒、入账允许；冻结中销户被拒；休眠未满 365 天（364 天）被拒；唤醒需 KYC 复核通过。
- 销户：余额 1500.00 ≠ 0 被拒，出清后销户 `CLOSED`，终态拒绝激活，销户后可重开。
- 失败路径：绕过函数 `UPDATE` 被 `account_state_guard` 拒（余额 1000000 分 ≠ 0、KYC=INIT）；`account_event` 的 UPDATE/DELETE 被只追加触发器拒。
- 可退：事务内误冻结 `FZ-TMP`，`ROLLBACK` 后 `state=ACTIVE`、冻结单残留 0 条。
- 最终：4 个账户（ACTIVE / CLOSED / PENDING / ACTIVE），台账 25 条。

金额以「分」存储、展示为两位小数；时间戳与回显顺序固定，重复运行结果一致。
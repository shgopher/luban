# 65.6-lifecycle：租户生命周期与开通生产版

[65.6 租户生命周期与开通](../../../v2/L4-组件与技术/65-多租户SaaS/65.6-租户生命周期与开通.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库状态机，不依赖数据库和网络，把两家租户从申请、开通失败补偿、试用转付费、欠费停服到注销交接、保留期满彻底删除走一遍。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`request_id` 唯一约束保证申请幂等，`allowed_transition` 表加触发器限制状态迁移，`provisioning_step` 台账记录每步状态并支持逆序补偿与重试，`export_handover` 回执作为关闭的前置条件。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/65.6-lifecycle`（go 1.24） |
| `principle/main.go` | 纯 Go 生命周期状态机：申请幂等、四步开通与逆序补偿/重试、试用到期停服与续费恢复、注销冷静期撤回、导出交接、保留期满删除 |
| `prod/schema.sql` | `tenant`、`tenant_event`（append-only 台账）、`provisioning_step`、`export_handover`、`allowed_transition` 与 `tenant_state_guard` 触发器；函数 `apply_tenant`、`transition_tenant`、`provision_tenant`、`deliver_export` |
| `prod/flow.sql` | 两家租户完整时间线：开通第 3 步失败补偿后重试、欠费宽限与补缴、注销冷静期两次关闭被拒、closed 后越界操作被拒、保留期前删除被拒、2031-03-25 彻底删除 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban656-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（42 行） |
| `raw/02-prod.txt` | 生产版真实回显（65 行，含 4 条预期报错与 20 条迁移台账） |

## 跑法

需要 Docker（会启动 `luban656-pg`，端口 127.0.0.1:15436，跑完删除容器和 `/tmp/luban656-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过。

- 申请幂等：1 月 1 日重复提交 `req-001`，返回已有 `t-001`，未新建第二家。
- 开通失败补偿：第 3 步「创建首位管理员」失败后，步骤台账显示第 1、2 步 `compensated`、第 3 步 `failed`，租户落到 `provisioning_failed`；次日重试成功进入 `trial`，试用期到 2026-01-18（14 天）。
- 停服可恢复：t-002 试用到期（2026-01-22）进入 `suspended`，1 月 25 日付款回到 `active`，数据保留。
- 注销前置条件：冷静期到 2026-03-22，3 月 10 日关闭被拒；3 月 23 日无导出交接回执关闭被拒；3 月 24 日导出 12347 行、SHA-256=`bd27f1b3a9c4…` 签收后才进入 `closed`。
- 不可逆与保留期：`closed` 后执行 `pay` 被拒「当前 state=closed，不能执行 pay」；2031-03-24 前彻底删除被拒「账务凭证保留期到 2031-03-24」；2031-03-25 进入 `purged`。
- 最终状态：`t-001 state=active`，`t-002 state=purged`；`tenant_event` 台账共 20 条，每条记录 `from_state -> to_state [event] by operator` 与时间。
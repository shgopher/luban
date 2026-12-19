# 69.6-lifecycle：设备生命周期与台账

对应正文：[v2/L4-组件与技术/69-物联网/69.6-设备生命周期与台账.md](../../../v2/L4-组件与技术/69-物联网/69.6-设备生命周期与台账.md)

两层演示：原理版是纯 Go 标准库的内存台账与状态机（批量导入、激活幂等、绑定 / 转移、退役 / 报废、保留期清理）；生产版用 PostgreSQL 16.16 把同一套规则落成表结构、唯一约束、条件更新与只追加触发器。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：固定日期输入，逐条演示状态流转、幂等、保留期与只追加台账 |
| `prod/schema.sql` | 生产版表结构：`device`、`device_event`、`activation_request`、合法性约束与 `deny_device_event_change()` 触发器 |
| `prod/flow.sql` | 生产版流程：`activate_device` / `bind_device` / `transfer_device` / `retire_device` / `scrap_device` / `purge_data` 函数与失败路径演示 |
| `run.sh` | 一键复现：Go 容器跑原理版 + `postgres:16-alpine` 跑生产版，自动清理容器 |
| `raw/00-env.txt` | 本轮环境：Darwin 24.6.0 arm64 / Docker 29.9.2 / Go 1.27.1 / PostgreSQL 16.16 |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | PostgreSQL 生产版真实回显 |

## 复现

```bash
bash run.sh
```

脚本起容器 `luban696-pg`（端口只绑 `127.0.0.1:15469`），跑完 `docker rm -f` 删容器并删除临时数据卷；`raw/` 中的输出由本脚本生成。

## 关键回显

- 批量导入 5 行：`total=5 created=3 duplicate=1 invalid=1`；生产版重复行幂等返回已有设备。
- 激活错码被拒；同一 `req=act-1` 重放幂等，不重复写台账。
- D-1001 退役（2026-06-01）→ 不能 `activate` → 2026-06-10 重新绑定给「小张」（`retired → bound`，保留期取消）。
- D-1002 退役（2026-06-15，遥测保留到 2026-12-12）→ 2026-07-01 清数据被拒 → 2026-07-02 报废 → `bind`/`activate` 被拒 → 2026-12-13 清理遥测 `1234567` 行，台账仍保留到 `2031-06-15`。
- 台账 13 条只追加；对 `device_event` 执行 `UPDATE` / `DELETE` 均被触发器拒绝。
- 可退：迁移前 `pg_dump -Fc` 备份 20,889 字节；模拟坏迁移（加 `bad_no_bound` 约束）后更新 bound 设备报 `violates check constraint`；`pg_restore --clean --if-exists` 还原后坏约束残留 0、bound 设备数 1、台账仍 13 条。

> 回显里的时间戳是固定输入日期（原理版写死，生产版由 SQL 传入），不是当前系统时间。
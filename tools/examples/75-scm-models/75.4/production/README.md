# 75.4 生产版：PostgreSQL 16 运单轨迹与 ETA 重算

- 对应节：[75.4 运输 TMS 与轨迹 ETA](../../../../v2/L4-组件与技术/75-供应链与物流架构/75.4-运输TMS与轨迹ETA.md)
- 产品与版本：PostgreSQL 16（Docker 镜像 `postgres:16-alpine`，实跑版本见 `raw/00-version.txt`）
- 时钟：`clock.as_of = 2026-12-18 12:00:00+08`，固定时间让输出可逐字复现；真实系统用 `now()`

## 跑法

```bash
bash verify.sh
```

脚本启动一次性容器 `luban754pg`（`--rm` + 退出时 `docker rm -f`），顺序执行 `sql/` 下 01–09，原始回显落到 `raw/`：

| 步骤 | 文件 | 演示什么 |
|---|---|---|
| 0 | `00-version.txt` | PostgreSQL 版本 |
| 1 | `raw/01-initial-eta.txt` | 历史分段 P50 + 已发生段实际值，算出三票初始 ETA |
| 2 | `raw/02-late-event-bug.txt` | 失败路径：断网续传 event_id 更大但 occurred_at 更早，按 event_id 判状态会倒退 |
| 3 | `raw/03-recompute.txt` | 按 occurred_at 重算，事务内先删后写，幂等 |
| 4 | `raw/04-exception-alert.txt` | 距最近有效扫描 >48h 判为轨迹超时，ETA 不可信 |
| 5 | `raw/05-bad-sign-scan.txt` | 错扫签收事件把 w1 的 ETA 拉到 59h |
| 6 | `raw/06-void-reversal.txt` | 可退：事件置 voided 留痕，重算回 69.5h |
| 7 | `raw/07-rollback.txt` | 失败路径：负 ETA 触发 CHECK，整笔回滚，旧值保留 |

数据是合成的（三票运单 + 40 条历史分段样本），所有数字与正文一致。
# 75.9-dispatch：末端配送与调度示例

[75.9 末端配送与调度](../../../v2/L4-组件与技术/75-供应链与物流架构/75.9-末端配送与调度.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库；四件事——朴素轮询派单（按订单号分给 4 名在线骑手）vs 插入式合单调度（订单按时间窗截止升序，逐单试插每个在线骑手路线的每个位置，容量 + 时间窗双约束，取里程增量最小）、单人运力反例（只剩 R1：接 4 单、转第三方 4 单）、骑手 R2 请假下线后回池重派。
- `prod/`：PostgreSQL 16.16 可运行生产版：`station` / `rider` / `delivery_order`（时间窗 CHECK）/ `assignment`（`order_id` 主键一对一 + `UNIQUE(rider_id, seq)`）/ `dispatch_log` / 反例对照表 `assignment_naive`；函数 `order_eta`（沿线算 ETA）、`assign_order`（订单待派 → 骑手在线 → 容量 → ETA 不超窗四道关）、`dispatch_orders`（按截止升序逐单试派，接不住转第三方）、`rider_offline`（下线回池）、`reassign_order`（改派失败子事务回滚保留原分配）；视图 `rider_workload`。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/75.9-dispatch` |
| `principle/main.go` | 纯 Go：8 张即配订单、4 名在线骑手（R5 请假）；朴素派单 1 单超时（O7 超时 5.8 分钟）、总里程 31.8 公里；优化调度 0 超时、0 转第三方、总里程 34.4 公里；单人反例转 4 单；R2 下线 3 单回池重派后仍 0 超时 |
| `prod/schema.sql` | 6 张表 + 视图 + 5 个函数 |
| `prod/flow.sql` | 6 段流程：种子、无约束表把 6 单 10 箱塞给 R1 照收、派单四道关（离线/超时/超容量拦截与 3 单通过）、批量派单 5 派 0 转、R2 下线回池 2 单重派（1 派 1 转第三方）、改派被拦原分配不变、骑手工作台与派单日志 |
| `run.sh` | 一键复现：原理版 + `postgres:16-alpine` 跑 schema 与 flow，结束删除容器 `luban759-pg` 与 `/tmp/luban759-gocache` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | 生产版真实回显（含预期拦截的 NOTICE 原文） |

## 跑法

需要 Docker（启动 `luban759-pg`，跑完删除）：

```bash
bash run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过。

- 原理版朴素派单（按订单号轮询）：8 单全部派出、**超时 1 单**（R3 的 O7 ETA 30.8 分钟 > 截止 25 分钟，超时 5.8 分钟）、总里程 31.8 公里。
- 原理版优化调度（截止升序 + 插入式合单）：R1 4 单 8.8 公里 6/6 箱、R2 3 单 15.4 公里 5/6 箱、R3 1 单 10.3 公里、R4 空闲；**8 单全派、0 超时、0 转第三方**，总里程 34.4 公里（为保时效多跑 2.6 公里）。
- 单人反例：只剩 R1（容量 6 箱），接 O7/O1/O2/O5 共 6 箱 4 单，O3/O4/O6/O8 共 4 单转第三方。
- R2 请假下线：名下 O3/O6/O4 回池重派给 R3，R4 接 O8，仍 0 超时、0 转第三方。
- 生产版：无约束表把 6 单 10 箱塞给 R1「超容量照收」；`assign_order` 拦「骑手 R5 不在线（状态 offline）」「超时：O7 … 预计 51.6 分钟到达 > 时间窗截止 25 分钟」「超容量：骑手 R1 已载 5 箱 + 本单 2 箱 > 容量 6 箱」；`dispatch_orders('S1')` 派 5 转 0，全表 8 单 assigned 且 0 超时。
- 生产版异常：`rider_offline('R2')` 回池 2 单（O6/O7），重派 O6→R4 ETA 44.9，O7 无骑手可接转第三方；`reassign_order('O8','R5')` 与 `('O8','R1')` 都被拦且 O8 仍在 R3；工作台 R1 3 单 5 箱 10.1 公里、R3 2 单 3 箱 10.4 公里、R4 2 单 4 箱 13.0 公里。
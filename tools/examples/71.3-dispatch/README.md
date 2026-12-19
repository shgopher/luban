# 71.3-dispatch：从「附近」到派单调度（71.3 增补配套）

[71.3 附近的人与距离计算](../../../v2/L4-组件与技术/71-地理位置服务/71.3-附近的人与距离计算.md) 增补小节「从“附近”到派单调度」的配套代码与原始输出。

## 原理版（Go，只用标准库）

```bash
cd tools/examples/71.3-dispatch/principle
go run .      # 候选骑手打分、贪心 vs 批量匹配、接单/超时/离线/暂停状态机
```

代码在 `principle/main.go`：`score()` 用距离 0.55 + 评分 0.15 + 接单率 0.15 + 负载 0.15 打分；逐单贪心总取货距离 5200 m，批量最优 450 m；5 单状态机跑出「一次派成 3、超时重派 1、离线重派 1、暂停拦截 1、待派 0」。原始回显见 `raw/01-principle.txt`（`golang:1.27.1-bookworm`，`--network none`）。

## 生产版（Redis 8.10.2 + Lua）

```bash
cd tools/examples/71.3-dispatch/prod
./verify.sh   # 起 redis:8.10.2 → 跑 5 个 Lua 脚本 → 打印真实回显 → 删容器
```

- `lua/claim.lua`：原子占位，返回 `1` 成功 / `-1` 订单已被占 / `-2` 调度暂停 / `-3` 骑手忙碌 / `-4` 骑手离线；`PX` 锁 30 s。
- `lua/accept.lua`：接单（校验 owner 是本人 pending，清锁改为 accepted，重复接单返回 `-1`）。
- `lua/timeout.lua`：接单超时回收（锁过期才回收，释放骑手 busy、订单回 pending、记指标）。
- `lua/offline.lua`：骑手离线（删在线标记 + 带单订单回池）。
- `lua/release.lua`：回滚/人工改派（撤销已接单订单）。
- 实测：重复派单 `-1`、忙碌 `-3`、离线 `-4`；未超时扫描 `-1`、过期后 `1`（期间 `r3_busy_exists=1` 说明锁过期不会自动释放骑手，必须靠扫描回收）；离线回池后改派成功；`dispatch:paused` 拦截返回 `-2`、删除后恢复；10 个骑手并发抢 `o6` 只有 1 个返回 `1`；指标 `claim_ok=9 accept_ok=7 timeout_reassign=1 offline_reassign=1 rollback=1`。原始回显见 `raw/02-prod.txt`。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/01-principle.txt` | 原理版输出（打分表、贪心 vs 批量、状态机与履约指标） |
| `raw/02-prod.txt` | 生产版 Redis 8.10.2 完整回显（5 个 Lua 场景 + 并发抢单 + 指标） |
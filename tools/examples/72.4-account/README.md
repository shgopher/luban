# 72.4-account：全球账号与区域归属示例

[72.4 多地域部署与就近接入](../../../v2/L4-组件与技术/72-国际化与多地域/72.4-多地域部署与就近接入.md) 增补小节「全球账号与区域归属」的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库和网络；用「登录路由 / 区域权限 / 迁移冻结与校验 / 切换挡旧缓存 / 回滚」五组场景把账号归属跑一遍。
- `prod/`：PostgreSQL 16.16 的可运行生产版：`account`、`account_route`、`region_move` 三张表（单账号仅一张活跃迁移单的部分唯一索引），函数 `request_route`（stale generation 拒绝）、`authorize_region`（跨区拒绝）、`write_account`（冻结期拒绝写）、`begin_move`、`verify_copy`（校验失败落 aborted 并解冻）、`cutover_move`、`rollback_move`。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/72.4-account` |
| `principle/main.go` | 纯 Go 演示：客户端在 us 登录仍回 home=eu、EU 账号读 US 资源被拒、迁移冻结期写被拒、校验 1198/1200 失败保持 eu 并解冻、切换后 gen=2 旧缓存 gen=1 被拒、无写入可回滚回 eu gen=3、新区域写 1 次后回滚被拒 |
| `prod/schema.sql` | 表 `account`（`home_region` / `region_gen` / `write_frozen` / `writes_since_move`）、`account_route`（路由缓存）、`region_move`（`copying/verified/done/rolled_back/aborted` + `region_move_one_active` 唯一索引）；函数 `request_route`、`authorize_region`、`write_account`、`begin_move`、`verify_copy`、`cutover_move`、`rollback_move` |
| `prod/flow.sql` | 6 段流程：登录路由 eu\|1、跨区权限拒绝、冻结写被拒、校验失败落 aborted 并解冻、重跑 M1R 校验通过、切换 gen=2 旧缓存被拒与回滚 gen=3、再迁移 M2 后写入 1 次回滚被拒、未校验就切换/未知账号报错、最终三表 |
| `run.sh` | 一键复现：Go 原理版 + 拉 `postgres:16-alpine` 跑 schema 与 flow，结束时删除本轮容器 `luban724a-pg` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显（20 行） |
| `raw/02-prod.txt` | 生产版真实回显（51 行，含预期报错原文） |

## 跑法

需要 Docker（会启动 `luban724a-pg`，端口 127.0.0.1:15424，跑完删除容器和 `/tmp/luban724a-gocache`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16。

- 登录路由：客户端在 us 登录，账号 A-EU 归属 eu → 路由到 `eu|1`（就近不等于归属）。
- 区域权限：EU 账号读 us 资源报 `区域权限拒绝: 账号 A-EU 归属 eu，不能访问 us 资源`，读 eu 通过。
- 迁移冻结：`begin_move` 后 `write_account` 报 `迁移冻结期间拒绝写: 账号 A-EU`。
- 校验失败：1198/1200 → 返回 `aborted: 复制校验失败 行数 1198/1200 checksumOK=t，保持原归属`，迁移单落 `aborted`，账号解冻仍 `eu|1`（`RAISE` 会回滚函数内 UPDATE，所以失败用返回值报告）。
- 切换与挡旧缓存：M1R 校验通过后 `cutover_move` → gen=2，旧缓存 `request_route('A-EU',1)` 报 `stale generation: 客户端 gen=1 已是旧值，当前 2`，gen=2 返回 `us|2`。
- 可退：新区域无写入时 `rollback_move('M1R')` 得 gen=3、home 回 `eu`，旧缓存 gen=1 自然被挡；再迁移 M2 后 `write_account` 1 次，`rollback_move('M2')` 报 `不能回滚: 新区域已有 1 次写入，只能向前修`。
- 失败路径：未校验就 `cutover_move('M3')` 报 `不能切换: 迁移单 M3 当前 state=copyings（必须先校验通过）`；`verify_copy('M3',1200,false)` 落 `aborted` 并解冻 B-JP；未知账号 `NO-SUCH` 报 `账号不存在`。
- 最终表：`A-EU|us|4|f|1`、`B-JP|jp|1|f|0`；迁移单 `M1 aborted`、`M1R rolled_back(gen=2)`、`M2 done(gen=4)`、`M3 aborted`。
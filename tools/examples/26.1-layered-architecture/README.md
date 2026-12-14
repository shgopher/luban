# 26.1 分层架构 · 可复跑示例

对应：[26.1 分层架构](../../v2/L2-架构风格/26-分层与依赖/26.1-分层架构.md)。

两层演示：

- `principle/main.go`：四层放进一个文件，只看「谁认识谁」。输入固定四条，输出在 `raw/local-principle.txt` 与 `raw/remote-principle.txt`。
- `production/main.go`：真实 Go `net/http` 服务 + 九段中间件链；`production/run-demo.sh` 串起成功、幂等重放、越权、校验失败、panic、限流、错序复现与回滚。

## 跑法

```bash
cd tools/examples/26.1-layered-architecture

# 原理版
go run ./principle

# 生产版（本机）
cd production
OUT=../raw/local.txt PORT=18061 bash run-demo.sh

# 生产版（远程 Linux 同法）
# 把本目录 scp 到服务器后：
cd production
OUT=../raw/remote.txt PORT=18061 bash run-demo.sh
```

前置：Go 1.24+（本机实测 1.27.1，远程实测 1.24.5）、`curl`、可用回环端口 18061–18063。无需数据库、Redis 或第三方 Go 包。演示令牌写死为 `good-token`，只用于本地验证，不是真实凭证。

## 真实输出要点

原理版两端逐字一致：

```text
创建成功：O1 应付 8500 分（原价 10000 分）
创建成功：O2 应付 18308 分（原价 19900 分）
创建成功：O3 应付 500 分（原价 500 分）
创建失败：金额必须大于 0
当前共 3 单
```

生产版两端除 `Date`、日志时间戳、`Content-Length`（响应体长度受日期行影响）外逐字一致。关键计数：

```text
good:  {"authz_denied":1,"authz_pass":4,"idempotent_dup":1,"idempotent_new":6,"orders_created":2,"ratelimit_pass":5,"ratelimited":1,"requests":7,"tokens_left":0,"validate_calls":4}
legacy:{"idempotent_new":1,"orders_created":0,"ratelimit_pass":1,"requests":1,"tokens_left":19,"validate_calls":1}
```

两端差异就是顺序的代价：good 链里未认证请求在 `authz` 就被拦下，没走到 `validate`；legacy 链把 `validate` 放到 `authz` 前面，未认证 + 坏参数的请求也做了一次校验，`authz_denied` 一次都没发生。

## 失败路径与可退

`run-demo.sh` 已按固定顺序覆盖：

| 场景 | 真实响应 | 在哪一层被拦 |
|---|---|---|
| 同幂等键重放 | 409 `IDEMPOTENT_DUP` | `idempotent` |
| 未认证 + 坏参数 | 401 `UNAUTHORIZED` | `authz`（good 链） |
| 已认证 + 坏参数 | 400 `INVALID_PARAM` | `validate` |
| 处理器 panic | 500 `internal error` | `recovery` |
| 令牌耗尽 | 429 `RATE_LIMITED` | `ratelimit` |
| 切到错序 | 400 且 `validate_calls=1` | `validate` 早于 `authz` |
| 切回正确链 | 200 | `CHAIN=good` |

可退命令：`CHAIN=good RATE_LIMIT=20 ./server -addr :18063`。脚本只 kill 自己记录的服务 PID，不删任何文件；重启即回到正确链。

## 漂移说明

- `Date` / 日志时间戳随运行时间变化；正文只引用与顺序、计数有关的行。
- `elapsed_ms` 本机与远程可能都是 0，机器负载高时会漂；判据是「有这个字段」，不是具体毫秒数。
- `X-Lang`、`X-Trace-Id` 由请求头与进程内计数决定，重跑时序号从 001 重新开始。
- 限流窗口为 60 秒固定窗口；若上一轮请求刚跑完，请换新端口或等窗口过去。脚本已用 18061–18063 三个端口规避。

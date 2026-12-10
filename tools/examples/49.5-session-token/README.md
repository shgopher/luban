# 49.5-session-token：登录态与令牌生命周期

[49.5 登录态与令牌生命周期](../../../v2/L4-组件与技术/49-身份与访问管理/49.5-登录态与令牌生命周期.md) 的配套示例，两层：

| 目录 | 回答什么 | 依赖 |
|---|---|---|
| `principle/` | 一次登录 = 一个 family，refresh token 一次性使用、链式轮转；重放就整族撤销。40 行，`go run .` 直接跑 | 只要 Go |
| `prod/` | 真实 Redis + go-redis v9.7.0：Lua 原子轮转、10–30s 宽限期、jti 黑名单、用户版本号、fail-open / fail-closed 的分界 | Redis 8.x + Go 1.21+ |

`principle/` 额外跑了「两个副本各自轮转同一个 token」：A 发 `A-rt-002`，B 发 `B-rt-001`，家族分叉。这一条就是原理版上不了生产的原因。

## 跑法

```bash
bash verify.sh
```

脚本自己起一个不落盘的临时 Redis（`--port 6390 --save '' --appendonly no`），跑完关掉。五段：环境、主流程、严格模式、重启后撤销是否还在、`-race` 并发检查。

单独跑：

```bash
cd principle && go run .
cd prod && go run .                  # 宽限期 20s
cd prod && go run . -grace 0         # 严格模式（回滚开关）
cd prod && go run . -shift 40        # 把「现在」往后拨 40s，不用 sleep
```

时间全部由 `-shift` / `-grace` 注入，所以跨过宽限期不需要真的等 20 秒。

## 真实输出

| 文件 | 内容 |
|---|---|
| [principle/REPORT-principle.txt](principle/REPORT-principle.txt) | 七步轮转表 + 两副本分叉 |
| [prod/REPORT-prod.txt](prod/REPORT-prod.txt) | `verify.sh` 全量输出（Redis 8.10.2 / Go 1.27.1 / go-redis v9.7.0） |

主流程的 12 行里，四行是这一章要证明的东西：

```text
| 3 | 弱网重试同一个 rt-… (＋5s) | GRACE → rt-…（同一条） | 幂等，不误杀 |
| 4 | 超宽限期重放 rt-… (＋40s)  | REPLAY                  | 整族撤销 |
| 9 | 30 并发重试同一个 rt-…     | map[GRACE:29 OK:1]      | Lua 原子性：族内只签发 1 条新令牌 |
| 12 | 本地验签 5000 次          | 66.9 µs/次              | 令牌 331 字节（8 条声明） |
```

## 三个可复用的结论

1. **宽限期不是补丁，是 SQL 里 `INSERT ... ON CONFLICT DO NOTHING` 的等价物**：同一个刷新请求重放两次，结果必须一样。宽限期=0 时第 3 行直接变 `REPLAY`，正常用户当场被踢——这就是回滚开关的意义，也说明这个值不能拍。
2. **撤销列表扛不住重启就等于没有**：`restart-check` 写入 `revoked:jti:probe`（TTL 15m），`SHUTDOWN NOSAVE` 重启后 `EXISTS` 返回 0、`DBSIZE` 返回 0。撤销要真的生效，Redis 必须开持久化或 `WAIT` 到副本，否则「已撤销」只是内存里的一个愿望。
3. **同一条依赖挂掉，两种判定必须反着走**：第 10 行撤销查询失败 → 放行（TTL 兜底），第 11 行轮转失败 → 拒绝（没有兜底）。判断标准是「有没有一个不依赖该组件的兜底」，不是「安全组件一律 fail-closed」。

## 边界（没验的部分）

- 单机 Redis，没验 Cluster / Sentinel / 主从切换；Cluster 下 `EVAL` 要求脚本里的 key 同槽，需要给 `rt:` 与 `fam:` 加同样的 hash tag。
- 没验真实网络 RTT：撤销查询在本机回环上接近 0，生产上是 0.2–2ms 一次，见 [47.4 鉴权与限流应放在哪一层](../../../v2/L4-组件与技术/47-网关与入口/47.4-鉴权与限流放在哪一层.md)。
- 没验 TLS、没验网关层的令牌透传；没做 refresh token 的加密存储（演示里它就是随机 ID）。
- 验签成本是单核串行循环的均值，会随机器与 Go 版本漂；正文按范围写（66–69 µs）。

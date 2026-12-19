# 74.5 生产版：Redis 8.10.2 + Lua 原子脚本做频控与预算扣减

对应文章：[74.5 预算频控与效果衡量](../../../../../v2/L4-组件与技术/74-广告与营销架构/74.5-预算频控与效果衡量.md)

## 跑法

前置：Linux + Docker，本地已有 `redis:8.10.2` 与 `golang:1.27.1-bookworm` 镜像。

```bash
cd tools/examples/74-ad-models/74.5/production
bash verify.sh
```

脚本会：

1. 建网络 `luban745-net`，起一次性容器 `luban745-redis`（`--save '' --appendonly no`，只做实验）；
2. 在 `golang:1.27.1-bookworm` 容器里依次跑 8 个子命令；
3. 用 `docker pause` 模拟 Redis 卡死测超时，`unpause` 后继续；
4. 结束时删除容器和网络。

依赖：`github.com/redis/go-redis/v9 v9.24.1`（`go.mod` / `go.sum` 已锁定）。

## 8 个子命令对应正文的哪条结论

| 子命令 | 验证什么 | 正文对应 |
|---|---|---|
| `atomic` | 200 并发打同一用户、上限 3 次，Lua 精确放行 3 次，频控计数=3、预算扣 3 分、TTL 48h | 「可验：Lua 原子脚本」 |
| `race` | 同样负载换成「先 GET 再 INCR」的非原子写法，放行超过 3 次 | 失败路径一：竞态超发 |
| `budget` | 100 元预算（10000 分）× 15000 次并发，非原子写法超支，Lua 原子写法正好 10000 | 失败路径二：预算超支 |
| `ttl` | 三种 TTL 写法：不设过期 TTL=-1 / 只给 7 秒导致提前失效 / 设 48 小时兜底 | 失败路径三：过期时间 |
| `noscript` | `SCRIPT FLUSH` 后 `EVALSHA` 报 NOSCRIPT，代码回退 `EVAL` 后成功 | 失败路径四：脚本缓存丢失 |
| `degrade` | 打开降级开关 `fc:degrade` 只停频控、不停预算，删开关后恢复 | 「可退：降级开关」 |
| `timeout` | `docker pause` 后客户端 200ms 超时，给出 fail-open / fail-closed 两种策略 | 失败路径五：超时 |
| `holdout` | FNV-1a 哈希把 100 万 uid 分成 10% 对照组 / 90% 实验组，换盐结果完全重排 | 「效果衡量：holdout 分流」 |

## 数据模型

- 频控计数：`fc:{c745}:u42:20261218`，Redis 字符串是计数器的值，TTL 48 小时（key 自带日期，48 小时只是防泄漏）。
- 预算余额：`budget:{c745}:20261218`，单位**分**，`DECRBY` 扣减，不设 TTL 改为每日 key 自然切换。
- 降级开关：`fc:degrade`，存在即停频控。
- hash tag `{c745}` 保证两个 key 在 Redis Cluster 下落到同一个槽，才能被同一个 Lua 脚本操作。

## 文件

- `main.go`：8 个子命令 + 原子 Lua 脚本。
- `go.mod` / `go.sum`：模块 `luban/74.5/production`，go-redis v9.24.1。
- `verify.sh`：一键起 Redis 容器并跑 8 个子命令。
- `raw/verify.txt`：远程 Ubuntu Docker 的真实回显（2026-12-18）。

## 真实输出摘要（远程 Ubuntu 24.04.1 + Docker 29.10.2，2026-12-18）

| 子命令 | 真实回显 |
|---|---|
| `atomic` | 放行 3；超频拒绝 197；预算不足 0；异常 0；频控计数=3；预算余额=99997 分；TTL=48h0m0s |
| `race` | 放行 19 次（应≤3，超发 16 次）；频控计数=19；预算余额=99981 分（随调度浮动，前几轮跑出过 13、23 次） |
| `budget` | 非原子：放行 10074；预算不足 4926；余额 -74 分（超支 74 分）。Lua 原子：放行 10000；预算不足 5000；余额 0 分 |
| `ttl` | 写法 A `TTL=-1`（永不过期）；写法 B `TTL=7 秒；8 秒后 key 存在=0`；写法 C `TTL=172800 秒` |
| `noscript` | `sha1=8c7de876d0a5…`；脚本缓存清空后 `err=NOSCRIPT No matching script. Please use EVAL.`；回退 `EVAL` 成功 code=2 |
| `degrade` | 正常 3 次全放行；打开开关后 2 次仍放行；关掉后 1 次返回 0（超频）；计数=3；预算余额=99995 分 |
| `timeout` | `docker pause` 后调用耗时 217ms，`err=i/o timeout`；fail-open / fail-closed 两种策略 |
| `holdout` | 100 万 uid：对照组 100156（10.02%），实验组 899844；u5 在盐 `exp-745-01` 为实验组、换盐 `exp-745-02` 为对照组 |

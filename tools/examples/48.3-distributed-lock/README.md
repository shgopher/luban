# 48.3-distributed-lock：租约、双持有、fencing

[48.3 分布式锁：双持有 / fencing](../../../v2/L4-组件与技术/48-配置与协调/48.3-分布式锁.md) 的配套代码，三个独立目录，各自一份 `raw.txt`（正文中的每个数字都来自这里）。

## 1. principle/ —— 原理版（纯 Go，无外部依赖）

一个进程里放三样东西：锁服务（发单调 token）、存储（比较 token 后写）、两个客户端。时钟是逻辑时钟，所以「暂停 6 秒」不用真的等。

```bash
cd principle && go run .
```

输出（`raw.txt` 原样）：无 fencing 时库存被扣两次到 98；有 fencing 时 A 的写被拒（`false`），库存停在 99；把写顺序反过来时两次都成功 —— fencing 拦不住「先落地、后被覆盖」。

## 2. sim/ —— 算一笔账（纯 Go，固定种子）

暂停分布 99% 在 0–200ms、1% 在 1–30s，跑 20 万次，统计「租约先过期 / 双持有窗口 / 被 fence 拒 / 静默丢更新」。

```bash
cd sim && go run .
```

四个数可以对账：后两列之和等于第二列。TTL 从 5 加到 30，双持有从 0.89% 降到 0.04%，但「静默丢更新」一直是 0.01%。

## 3. redis/ —— 生产版（真实 Redis 8.10.2 主从）

`go run . -scenario all` 会自己拉起两个 `redis-server`（6390 主、6391 从），跑完清理。也可以单跑 `-scenario s1|s2|s3|s4|s5`。

```bash
cd redis && go run . -scenario all
```

前置：本机有 `redis-server`（本机实测版本 8.10.2）、6390/6391 端口空闲。脚本里主库带 `--repl-diskless-sync-delay 0`，是为了让第一次全量同步立刻开始（默认 5 秒）；两个实例都关掉了持久化，否则「数据会丢」这件事观察不到。

五个场景：

| 场景 | 做了什么 | 会看到什么 |
|---|---|---|
| s1 | TTL 设 800ms，A 的业务跑 1 秒；A 用 `DEL` 解锁 | A 删掉了 B 的锁，C 也能进；换 Lua 后 A 返回 0 |
| s2 | 先 `REPLICAOF NO ONE` 提升从库，再让 A 去旧主加锁 | 旧主 `GET`=A、新主 `GET`=B；两个主各发出 token=1 |
| s3 | 存储侧 Lua 比较 `token > lastToken` | token=2 接受、token=1 返回 -1；「置为某值」时两次都成功 |
| s4 | 关掉两个实例后再加锁 | `connection refused`；fail open 与 fail closed 的区别 |
| s5 | 各 2000 次 `SET NX PX` 与 Lua 解锁 | 均值 32µs / p50 27µs / p99 90µs（本机 loopback，随负载浮动） |

## 会漂的数字

- `s5` 的微秒数随机器负载浮动（本机 Apple Silicon、单连接顺序执行），量级稳定在几十微秒；换机器要重测，别照抄。
- `s1` 的时间戳取决于 `sleep` 的实现，`1056ms` 这类值不是精确断言。
- `s2` 的 `slave_repl_offset` 是启动瞬间的值，随两边数据量变化。
- `sim` 的百分比固定（种子 42），改分布参数就要改正文数字。

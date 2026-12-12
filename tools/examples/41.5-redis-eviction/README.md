# 41.5-redis-eviction：真实 Redis 上的淘汰与过期

[41.5 淘汰策略与 TTL](../../../v2/L4-组件与技术/41-缓存/41.5-淘汰策略与TTL.md) 的**生产版**配套代码。

对着真实 Redis 8.10.2 跑八段实验：淘汰到底什么时候发生、不淘汰会报什么错、
`volatile-*` 怎么退化成 `noeviction`、LRU 与 LFU 在同一个「热 key 被洪泛」场景下的差别、
`OBJECT FREQ` 的计数长什么样、过期字典每条 TTL 占多少内存、
同一时刻过期与加抖动的过期速率差多少、以及主从架构里「过期 ≠ 删除」的真实样子。

## 跑法

需要 Redis 8.x 与 Go 1.27。**程序会 `FLUSHALL` 并改 `maxmemory` / `maxmemory-policy`，
只对下面这种一次性实例跑，不要对着生产实例跑。**

```bash
# 1. 起主从两个实例（端口别和别的实验撞；主库要开 debug 命令，第 ⑧ 段要用）
redis-server --port 6411 --save "" --appendonly no --enable-debug-command yes
redis-server --port 6412 --replicaof 127.0.0.1 6411 --save "" --appendonly no

# 2. 另开终端
cd tools/examples/41.5-redis-eviction
go run .
```

默认连 `127.0.0.1:6411`（主库）与 `127.0.0.1:6412`（从库），可用环境变量
`REDIS_MASTER` / `REDIS_REPLICA` 改。依赖：`github.com/redis/go-redis/v9 v9.7.0`。

从库没起时第 ⑧ 段会打印「跳过」并继续跑前七段；主库没开 `--enable-debug-command yes` 时第 ⑧ 段同样跳过。

## 真实输出（Redis 8.10.2 / go-redis v9.7.0 / Go 1.27.1 / macOS Apple M1）

原样输出见 `raw.txt`。要点：

```text
== ① maxmemory 8MB + allkeys-lru：写满之后淘汰真的在发生 ==
写入 120000 个 key（value 100 字节）用时 279ms，写入过程报错：<nil>
DBSIZE（还留着多少）      = 37913
evicted_keys 增量        = 82248（写入前 0）
used_memory / maxmemory  = 8.03M / 8.00M

== ② 换成 noeviction：写满之后第一条真实报错 ==
写到这个份上被拒：DBSIZE=36150（最后一批 1000 条里只有 150 条落库），evicted_keys 增量=0
Redis 返回的原始错误：OOM command not allowed when used memory > 'maxmemory'.

== ③ volatile-lru + 所有 key 都没设 TTL：退化成 noeviction ==
写到这个份上被拒：DBSIZE=36144（最后一批 1000 条里只有 144 条落库），evicted_keys 增量=0（一个都没淘汰）
Redis 返回的原始错误：OOM command not allowed when used memory > 'maxmemory'.

== ④ 同一个场景跑两遍：热 key 读 200 次后，被 7 万个冷 key 洪泛 ==
allkeys-lru  洪泛前热 key 存在=1 → 洪泛后存在=0；期间淘汰 62848 个，DBSIZE=37153
allkeys-lfu  洪泛前热 key 存在=1 → 洪泛后存在=1；期间淘汰 62693 个，DBSIZE=37308

== ⑤ OBJECT FREQ：allkeys-lfu 下频次计数长什么样 ==
刚写入、没被读过的新 key  freq = 5
被 GET 200 次的热 key      freq = 11
lfu-log-factor = 10，lfu-decay-time = 1（分钟）

== ⑥ 过期字典开销：12 万条 key 加 TTL 前后 used_memory 差多少 ==
加 TTL 前 used_memory = 21322336 字节，加完 = 24963936 字节
差值 3641600 字节 / 120000 条 = 约 30 字节/条

== ⑦ 5000 个 key 同一时刻过期 vs 加抖动：每 100ms 采样 expired_keys ==
同一时刻过期（全部 PX 2000）：5 秒内累计过期 5000 个，单个 100ms 窗口峰值 4575 个
加抖动（PX 2000 + 0~2000ms 随机）：5 秒内累计过期 5000 个，单个 100ms 窗口峰值 763 个

== ⑧ 主从：主库关掉主动过期后，过期 key 留在内存里；从库不主动删、读返回空 ==
过点 2 秒后：主库 DBSIZE=1、从库 DBSIZE=1（两边内存里都还留着这个 key）
从库读它：EXISTS=0、GET=""（已过期，读不到值；从库 expired_keys=0，一个都没自己删）
主库 GET 一次触发惰性删除：主库 expired_keys +1，主库 DBSIZE=0，从库 DBSIZE=0
```

## 每一段在证明什么

| 段 | 真实发生的事 | 生产含义 |
|---|---|---|
| ① | 写 12 万个 key，内存顶在 8MB，`evicted_keys` 涨了 8.2 万 | `maxmemory` 是硬上限，满了就由 `maxmemory-policy` 决定扔谁 |
| ② | `noeviction` 下写到 3.6 万个 key 后被拒，返回 `OOM command not allowed…` | 失败路径一：写操作直接报错，业务侧必须能接住这个错误 |
| ③ | `volatile-lru` + 没有 key 设 TTL，同样被拒且 `evicted_keys` 增量为 0 | 失败路径二：`volatile-*` 无人可挑时退化成 `noeviction` |
| ④ | 同一个热 key，LRU 被 7 万冷 key 冲掉、LFU 保住 | 批量导入 / 全表扫描是 LRU 的死穴；LFU 用历史频次挡住它 |
| ⑤ | 新 key `freq=5`，被读 200 次的热 key `freq=11` | Redis 的 LFU 计数是对数增长，且给新 key 初始分，不是纯计数 |
| ⑥ | 12 万条 TTL 让 `used_memory` 涨 3.6 MB，约 30 字节/条 | TTL 有固定内存开销，1 亿条就是 3 GB 量级 |
| ⑦ | 同一时刻过期时单个 100ms 窗口走掉 4575 个；加抖动后峰值降到几百到一千多 | 雪崩的形状就是「同一个窗口里几千个 key 一起消失」；抖动把它摊开 |
| ⑧ | 主库关掉主动过期后，过期 key 留在两边内存里；从库读到空值但不删 | 过期 ≠ 删除；从库只等主库的删除命令 |

## 可退

程序跑完会把实例恢复成 `maxmemory=0` + `maxmemory-policy=noeviction` 并 `FLUSHALL`。
中途想手动回滚：

```bash
redis-cli -p 6411 config set maxmemory 0
redis-cli -p 6411 config set maxmemory-policy noeviction
redis-cli -p 6411 debug set-active-expire 1   # 第 ⑧ 段关过主动过期
redis-cli -p 6411 flushall
```

生产实例上改 `maxmemory-policy` 是 `CONFIG SET` 即时生效、不用重启，但**先确认实例里没有不可丢的数据**：
`allkeys-*` 会淘汰所有 key，包括队列、会话这类「不能丢」的数据。

## 会漂的数字

- ① ② ③ 的 DBSIZE / `evicted_keys` 每次差几百：写入是 1000 条一批，失败那一批里前若干条已落库。
- ④ 的 LRU 结果**带随机性**：Redis 的 LRU 是采样近似（默认 `maxmemory-samples 5`），并且记录「多久没被访问」的时钟精度是秒级。
  程序在读热 key 之后停 1.5 秒，就是为了让热 key 的空闲时间在秒级时钟上明显落后于新写的冷 key；
  不停这一下，两边看起来一样新，LRU 可能不淘汰它。
- ⑤ 的 `freq` 在 11–13 之间漂：LFU 计数器是概率性递增的（`lfu-log-factor=10` 时，次数越多越难涨）。
- ⑦ 抖动的峰值在 600–1400 之间漂（随机数决定）；同一时刻过期那一组稳定在 4500–4700。

## 刻意没做的事

- **单机、单线程、没有 Cluster**：集群下淘汰是每个分片各自算的，`maxmemory` 也是按分片算。
- **没有压测回源**：⑦ 用「每 100ms 新过期的 key 数」当作回源压力的代理指标，没有真的打数据库。
- **没有做主从切换**：⑧ 只演示「过期 key 滞留」，没有演示 failover 之后这些 key 怎么处理。
- **没有测 `volatile-ttl` / `allkeys-random`**：它们的行为可以由 ①③ 推出来，需要时再补。

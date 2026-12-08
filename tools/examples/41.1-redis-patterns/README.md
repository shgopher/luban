# 41.1-redis-patterns：用真实 Redis 跑四种缓存模式

[41.1 缓存模式：旁路 / 读穿 / 写穿 / 写回](../../../v2/L4-组件与技术/41-缓存/41.1-缓存模式.md) 的生产版配套代码。

原理版（`41.1-cache-patterns`）用 `sleep` 模拟缓存和数据库，回答“一次写经过谁、崩溃丢什么”。这一版把缓存换成真实 Redis，回答“生产里怎么连、怎么设 TTL、缓存失败怎么办、写回怎么不丢”。

## 跑法

需要 Redis 8.x 和 Go 1.27。

```bash
# 1. 起一个本地 Redis；不要对着生产实例跑，脚本会删 demo:41.1:* 前缀的 key
redis-server --port 6391 --save "" --appendonly no

# 2. 另开一个终端
cd tools/examples/41.1-redis-patterns
go run .
```

默认连 `127.0.0.1:6391`，可以用环境变量改：

```bash
REDIS_ADDR=127.0.0.1:6379 go run .
```

依赖：`github.com/redis/go-redis/v9 v9.7.0`、`golang.org/x/sync v0.8.0`。

## 真实输出（本机：macOS / Apple M1 / Go 1.27.1 / Redis 8.10.2）

```text
Redis 已连接：127.0.0.1:6391

== ① 旁路：写库后删缓存 ==
写后 EXISTS=0（应 0，说明是删除而不是更新）
读 miss=20.61ms → "价 99"，回填后 TTL=30s；再读 hit=130µs
20 并发读冷 key：耗时 22ms，查库次数 1（singleflight 合并后应为 1）

== ② 读穿：客户端封装 loader + 空值缓存 ==
不存在的 key 读两次：loader 查库 1 次（应 1），空值标记 TTL=5s

== ③ 写穿：库与缓存同步写 ==
写缓存失败：context canceled
此时 DB="已发货"、缓存="已支付"（读到旧值），TTL 兜底=30s

== ④ 写回：Redis Stream + 批量刷库 ==
写入 50 条后刷盘 50 条：DB 写次数 +50（批量 1 次），PEL 未 ACK=0
崩溃：领取 10 条未 ACK，PEL=10；重启后从 PEL 刷回 10 条，DB 写 10 条，PEL=0
```

## 每一段在证明什么

| 段 | 真实发生的事 | 生产含义 |
|---|---|---|
| ① | 写库后 Redis key 不存在；第一次读回源 20.61ms 并回填 TTL；第二次读 130µs | 旁路是“删除 + 懒加载”，TTL 是删除失败的最后兜底 |
| ① | 20 个并发读同一个冷 key，DB 只被查 1 次 | singleflight 把回源合并，避免热点 key 击穿数据库 |
| ② | 不存在的 key 连读两次，loader 只调用 1 次 | 读穿由客户端封装；空值缓存挡穿透 |
| ③ | 模拟缓存写失败后，DB 是新值、Redis 是旧值 | DB 与 Redis 没有跨系统事务；失败必须删除 + 告警，TTL 兜底 |
| ④ | 50 条写先落 Redis Stream，一次批量刷库后才 XACK | 写回的缓冲不能放进程内存；ACK 必须在 DB 写成功之后 |
| ④ | 领取 10 条后“崩溃”，PEL 留 10 条；重启从 PEL 捞回并落库 | 用 consumer group 的 PEL 做崩溃恢复；写库失败就不 ACK |

## 这一版刻意没做的事

- **没有真实数据库**：`DB` 仍是进程内 `map` + 20ms 延迟，只为了让输出稳定。生产里把 `DB.Get/Set/SetMany` 换成 `*sql.DB` 或 ORM 即可，接口不变。
- **Redis 没开 AOF**：`--appendonly no` 让结果可重复。写回依赖 Redis 的持久化，生产必须开 AOF（`appendfsync everysec` 仍可能丢约 1 秒），资金类数据应把缓冲换成 Kafka / 数据库 outbox。
- **没有做多实例**：singleflight 只在单进程内合并；N 个实例仍会有 N 次回源，要配合分布式锁或逻辑过期。
- **没有做 Redis Cluster**：单机客户端配置；集群下 `MGET`、Lua、Stream 的 key 都要落在同一个 slot。
- **没有做“消费者崩溃后由别人接管”**：示例用同一个 consumer 名字从 PEL 恢复；多实例要配 `XAUTOCLAIM` 按空闲时间接管，并保证 DB 写幂等（至少一次投递会重复）。

## 为什么读穿 / 写穿 / 写回要自己写

Redis 只提供原语：`GET` / `SET` / `DEL` / `EXPIRE` / `XADD` / `XREADGROUP` / `XACK`。它没有内置 loader，也没有 `write-behind` 开关。读穿、写穿、写回是“谁调用这些原语、调用顺序是什么”的编排，所以只能在客户端封装层或中间层实现。Ehcache / Hazelcast 这类嵌入式缓存把 loader 和 write-behind 做成了配置项，Redis 不是那一类产品。

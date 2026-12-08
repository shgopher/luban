# 41.2-redis-two-level：真实 Redis + L1 + Pub/Sub 失效广播

[41.2 本地缓存与分布式缓存：本地缓存 / 分布式缓存 / 两级缓存](../../../v2/L4-组件与技术/41-缓存/41.2-本地缓存与分布式缓存.md) 的生产版配套代码。

两个“应用实例”各有一份 L1（LRU + TTL），共享一个真实 Redis 做 L2；写路径为“写 DB → 删 L2 → Pub/Sub 广播”，两个实例收到后各删 L1。示例还演示了 B 漏掉广播时，L1 TTL 如何兜底。

## 跑法

需要 Redis 8.x 与 Go 1.27。

```bash
# 1. 起本地 Redis；不要对着生产实例跑，脚本会删 demo:41.2:* 前缀的 key
redis-server --port 6391 --save "" --appendonly no

# 2. 另开终端
cd tools/examples/41.2-redis-two-level
go run .
```

默认连 `127.0.0.1:6391`。依赖：`github.com/redis/go-redis/v9 v9.7.0`、`golang.org/x/sync v0.8.0`。

## 真实输出（Redis 8.10.2 / go-redis v9.7.0 / Go 1.27.1）

```text
== ① 两级读路径 ==
A 冷读：21.32ms，来源 DB
B 再读：70µs，来源 L2
A 连续读 1000 次：平均 58ns（来源 L1）

== ② 写后广播失效 ==
A 收到失效=true，B 收到失效=true
A 再读："价 89"（DB），B 再读："价 89"（L2）

== ③ 广播丢失 + TTL 兜底 ==
B 订阅已停，100ms 后 B 读到："价 89"（L1，旧值）
等过 L1 TTL（1s）后 B 读到："价 79"（DB），本次耗时 21.52ms

== ④ 50 并发冷读：实际回源 1 次（singleflight 应只放 1 个）==

统计：A L1=1000 L2=0 DB=3；B L1=1 L2=2 DB=1；B 收到失效=1
```

## 每一段在证明什么

| 段 | 真实发生的事 | 生产含义 |
|---|---|---|
| ① | A 冷读走 DB（20ms 模拟延迟）并回填；B 直接命中 Redis，70µs | L2 省掉 DB 回源，但要付网络往返 |
| ① | 1000 次 L1 命中平均 58ns | 本地缓存比 Redis 快三个数量级 |
| ② | 写后 A、B 都收到失效，下一次读拿到新值 | 广播把不一致窗口压到“一条消息的延迟” |
| ③ | B 停掉订阅，100ms 内仍读到旧值；1s TTL 到期后才回源 | Pub/Sub 不保证送达，TTL 是最后兜底 |
| ④ | 50 个并发冷读只回源 1 次 | 进程内 singleflight 防击穿 |

## 刻意没做的事

- **DB 是模拟的**：`DB` 用 20ms 延迟的内存 map；生产换成 `*sql.DB` 即可，接口不变。
- **L1 TTL 只有 1s**：为了在几秒内演示 TTL 兜底；生产按“业务能忍多久旧值”设 1–5s。
- **没有真实多进程**：两个 Node 跑在同一进程里共享 Redis，但 L1、订阅协程、连接池都是各自独立的；跨进程行为一致。
- **Redis 没开 AOF**：Pub/Sub 本来就不持久化；L1 TTL 才是兜底。生产里纯缓存实例可关持久化，但不要把唯一数据只放 Redis。
- **没有 Cluster / 多可用区**：单机 6391；集群下 Pub/Sub 需要所有节点都订阅（或用 Redis 7 的 sharded pub/sub），`MGET`/Lua 的 key 还要同 slot。

## 生产注意事项

1. **订阅确认后再服务**：`Subscribe` 之后等一次 `Receive`，确认订阅成功再开放流量，否则启动瞬间的广播会漏。
2. **关闭顺序**：先取消订阅、关闭 PubSub、等监听协程退出，再关 Redis 客户端；反过来会看到 `discarding bad PubSub connection`。
3. **广播不是可靠消息**：需要更强保证时，改用 Kafka/RocketMQ 广播，或订阅数据库 binlog 做失效；Pub/Sub 只负责“快”。
4. **纯缓存实例单独部署**：`maxmemory-policy allkeys-lru` 会淘汰任何 key，不要和锁、队列、会话混部。
5. **监控**：L1/L2 命中率、回源 QPS、失效消息从发布到删除的延迟、Redis p99、P99 接口延迟。

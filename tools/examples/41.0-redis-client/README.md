# 41.0-redis-client：go-redis 的最小可用客户端与三条失败路径

[41.0 Redis 上手](../../../v2/L4-组件与技术/41-缓存/41.0-Redis上手.md) 的**生产版**。用 go-redis v9.7.0
接一台真实 Redis 8.10.2，演示连接池、超时、`redis.Nil` 与降级，以及线上一定会遇到的三条失败路径：
连不上、超时、内存写满。

## 跑法

需要 Redis 8.x 与 Go 1.27。**程序会 `FLUSHDB`、临时改 `maxmemory`，只对一次性实例跑。**

```bash
redis-server --port 6400 --save '' --appendonly no --daemonize yes
cd tools/examples/41.0-redis-client
go run .
```

依赖 `github.com/redis/go-redis/v9 v9.7.0`。默认连 `127.0.0.1:6400`，可用 `REDIS_ADDR` 改。
程序末尾会恢复 `maxmemory 0`，中途 panic 不会——所以别对着有数据的实例跑。

## 真实输出（Redis 8.10.2 / go-redis v9.7.0 / Go 1.27.1 / macOS Apple M1）

原样输出见 `raw.txt`：

```text
== ① 连接池与一条命令的三种结局 ==
命中      ：扫地机器人 79元（来自缓存） → cache
不存在    ："" → miss（redis.Nil 是「没命中」，不是「缓存坏了」）
    ↳ 缓存不可用（dial tcp 127.0.0.1:6398: connect: connection refused），已降级直查数据库
连不上时  ：扫地机器人 79元（来自数据库） → db-fallback
连接池    ：TotalConns=3 IdleConns=3 Hits=4 Misses=1

== ② 失败路径一：服务器被卡住 300ms，客户端等不到 ==
SET during-pause → i/o timeout
等了 247ms 才放弃：配的是 100ms 读超时 + 1 次重试，247ms ≈ 两次尝试的和。
重试把「一次超时」放大成「两次等待」——这是 42.5 超时重试要算的那笔账。

== ③ 失败路径二：maxmemory 5mb + noeviction，写到写不下 ==
第 1 个 2MiB value（上限 5mb）→ OK
第 2 个 2MiB value（上限 5mb）→ OOM command not allowed when used memory > 'maxmemory'.
第 3 个 2MiB value（上限 5mb）→ OOM command not allowed when used memory > 'maxmemory'.

== ④ 批量读写：循环 Get vs MGET / pipeline ==
循环 Get 1000 次：102.971ms（每次一条命令）
MGET 1000 个 key：445µs（一条命令）
差 231.4 倍——这就是原理版那笔往返账在生产客户端里的样子
```

## 三条失败路径怎么造

| 实验 | 手法 | 判据 |
|---|---|---|
| 连不上 | 客户端指向没人监听的 `127.0.0.1:6398` | `connection refused`，走 `db-fallback` |
| 超时 | 另一条连接发 `CLIENT PAUSE 300 ALL`，把服务器冻 300ms | `i/o timeout`，耗时 ≈ 2×ReadTimeout（含 1 次重试） |
| 内存写满 | `CONFIG SET maxmemory 5mb` + `noeviction`，连写三个 2MiB value | 第一个 OK，第二、三个 `OOM command not allowed` |

## 会漂的数字

- 超时那行的 247ms 在 240–260 之间漂；它由 `ReadTimeout × (MaxRetries+1)` 决定，不是随机数。
- 循环 Get 与 MGET 的倍数（本次 231x）随机器负载漂，量级在 150–250x。
- 「第一个 2MiB 成功、第二个失败」依赖空实例的 `used_memory` 基线（本机约 2.4 MB）。如果前一个实验残留了大 key，
  可能第一个就失败——`FLUSHDB` 后重跑即可。

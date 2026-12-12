# 41.3-redis-production：Redis + MySQL 接住穿透 / 击穿 / 雪崩

[41.3 缓存穿透 / 击穿 / 雪崩](../../../v2/L4-组件与技术/41-缓存/41.3-缓存穿透-击穿-雪崩.md) 的生产版配套代码。

真实 Redis 做缓存、真实 MySQL 做库，四个场景各对应一种故障：① 空值缓存 + 参数校验、② singleflight + Redis 重建锁、③ TTL 抖动、④ Redis 挂掉时的 fail-open + 回源限流。

## 跑法

需要 Go 1.27、`redis-server` 8.x、MySQL 8.x+。本节实测环境：`redis-server 8.10.2`、`MySQL 26.7.0`、`go-redis v9.7.0`、`go-sql-driver/mysql v1.9.3`、`golang.org/x/sync v0.8.0`。

```bash
# 1. Redis：单机、不持久化（纯缓存实例）。别对着生产实例跑，脚本会 FlushDB。
redis-server --port 6393 --save "" --appendonly no

# 2. MySQL：临时数据目录，不污染本机实例；密码留空，只监听 127.0.0.1
mysqld --initialize-insecure --datadir=/tmp/mysql413/data --basedir=$(brew --prefix mysql)
mysqld --datadir=/tmp/mysql413/data --port=33061 --socket=/tmp/mysql413/mysql.sock \
       --mysqlx=0 --log-error=/tmp/mysql413/err.log &
mysql -h127.0.0.1 -P33061 -uroot -e "CREATE DATABASE IF NOT EXISTS demo41_3"

# 3. 跑 ①②③
cd tools/examples/41.3-redis-production
go run .

# 4. 跑 ④（必须先停掉 Redis，让读路径真的走 fail-open 分支）
redis-cli -p 6393 shutdown nosave
go run . -only=4
redis-server --port 6393 --save "" --appendonly no   # 跑完再起回来
```

建表由程序自己完成（`prepare`）：`product(id BIGINT PRIMARY KEY, name VARCHAR(64), price INT)`，并插入 `id=42` 一行。

## 真实输出

```text
# go run . -only=1,2,3   （redis-server 8.10.2 在 6393，MySQL 26.7.0 在 33061）
== ① 穿透：100 个不存在的 ID × 100 次 = 1 万次请求 ==
   无缓存（对照组）：DB 10000 次
   空值缓存 + 参数校验：DB 100 次（100 个 ID 各回源一次）
   非法 ID（负数）1000 次：DB 0 次
   id=42 连读两次：命中 true、true，DB 1 次（第二次走缓存）
   创建后忘删空值键：创建前false → 创建并写入 DB 后false → DEL 之后true

== ② 击穿：一个热 key 刚过期，200 个并发同时到达 ==
   无缓存：DB 200 次
   单进程 singleflight：DB 1 次
   3 个实例、各自 singleflight（无锁）：DB 3 次
   3 个实例 + Redis 锁：DB 1 次
   持锁者崩溃：A 抢到=true，A 不释放；350ms 后 B 抢到=true（PX 租约兜底）

== ③ 雪崩：300 个 key 同时预热，TTL 名义值都是 300s ==
   warm:flat TTL 区间 300s–300s，摊在 1 个 10 秒桶里，最忙一桶 300 个
   warm:jit TTL 区间 270s–330s，摊在 7 个 10 秒桶里，最忙一桶 67 个

# redis-cli -p 6393 shutdown nosave 之后：go run . -only=4

== ④ 降级：Redis 连不上，fail-open + 回源限流 ==
   Redis Ping：dial tcp 127.0.0.1:6393: connect: connection refused
   1000 次请求 / 100 并发：放行 688，拒绝 312，DB 688 次，耗时 429ms
```

## 每一段在证明什么

| 段 | 真实发生的事 | 生产含义 |
|---|---|---|
| ① | 同样是「查不存在的 ID」，无缓存 1 万次全回源；加了空值缓存后每个 ID 只回源一次 | 空值 TTL 是「用一点点内存换掉重复回源」，代价是 TTL 内会说谎 |
| ① | 创建了数据但没删空值键，读接口连说两次「不存在」，`DEL` 之后才恢复 | 写路径必须删空值键，否则「创建成功仍报不存在」 |
| ② | 单进程 200 并发压到 1 次；三个「实例」各自 singleflight 就是 3 次 | singleflight 只在进程内有效，多副本必须再加跨进程锁 |
| ② | 持锁者不释放，350ms 后（PX=300ms）别人能接手 | 锁必须带过期时间，否则一个崩溃就锁死一个 key |
| ③ | 不抖动的 300 个 key 全落在一个十秒桶，抖动的落在 7 个桶 | 抖动只错峰，不减总量；峰值约降 4.5 倍 |
| ④ | Redis 连不上 → fail-open 读库，但只放行 688/1000 | 不限流的话 1000 次全打到 MySQL，那就是「缓存挂 → 库挂」 |

## 刻意没做的事

- **DB 用 `SLEEP(0.02)` 拉慢**：本机 MySQL 单次查询约 0.3ms，20ms 才看得见「并发 = QPS × 耗时」的效果；去掉 `SLEEP` 结论不变。
- **「3 个实例」是 3 个独立 Store**，跑在同一进程里：唯一共享的状态是 Redis 里的锁，所以跨进程结论一致；真跨进程还多了网络延迟。
- **单机 Redis，无主从 / Cluster / 多可用区**：主从切换那 40 秒在本机复现不了，正文按算账处理，不冒充实测。
- **没上布隆过滤器**：`BF.*` 命令要 RedisBloom 模块，普通 `redis-server` 会返回 `unknown command`（正文给了这条回显）；布隆的实测与参数推导在 `41.8 布隆过滤器`。
- **限流器是 25 行令牌桶**：只为演示 fail-open 时「放行多少、拒绝多少」，生产用 `golang.org/x/time/rate` 或网关限流。

## 哪些数字会漂

- **稳定**：① 的 10000 / 100 / 0 / 1、② 的 200 / 1 / 3 / 1、③ 的桶数（1 / 7）。
- **会漂**：③ 抖动那一行的「最忙一桶」在 50–70 之间（真随机）；④ 的放行/拒绝数（688/312）取决于限流器与 goroutine 调度，量级稳定。

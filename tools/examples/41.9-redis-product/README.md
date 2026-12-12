# 41.9-redis-product：真实 Redis 上的内存结构与单线程行为

[41.9 产品 (Redis / Memcached) 与内部结构](../../../v2/L4-组件与技术/41-缓存/41.9-产品与内部结构.md) 的**生产版**配套代码。

对着真实 Redis 8.10.2 跑六段实验：每个独立 key 的结构性内存开销、同样数据装进 hash
的省内存效果、每条 TTL 的稳态开销、大 hash 的 `HGETALL` 有多慢、`maxmemory` 下淘汰
的真实发生，以及写满之后 `noeviction` 的真实报错。

## 跑法

需要 Redis 8.x 与 Go 1.27。**程序会 `FLUSHALL` 并临时改 `maxmemory` /
`maxmemory-policy`，只对下面这种一次性实例跑，不要对着生产实例跑。**

```bash
# 1. 起一个干净实例（端口别和别的实验撞）
redis-server --port 6399 --save '' --appendonly no --daemonize yes

# 2. 另开终端
cd tools/examples/41.9-redis-product
go run .
```

默认连 `127.0.0.1:6399`，可用环境变量 `REDIS_ADDR` 改。依赖：`github.com/redis/go-redis/v9 v9.7.0`。

## 真实输出（Redis 8.10.2 / go-redis v9.7.0 / Go 1.27.1 / macOS Apple M1）

原样输出见 `raw.txt`。要点：

```text
== ① 1 万个独立 key（key 14 字节 + value 32 字节）==
内存增量 / 10000 = 105.0 B/key

== ② 同样 1 万条装进 100 个 hash（每个 100 field）==
h:000 的内部编码 = listpack
内存增量 / 10000 = 46.6 B/field

== ③ 12 万个短 key（t:N）：带 TTL 与不带 TTL 两组（完全沉降后）==
每条 TTL 的稳态开销 = 30.3 B/key

== ④ 10 万 field 的大 hash HGETALL（编码 hashtable，共 100000 条）==
单次 HGETALL：最快 20.047ms，5 次平均 22.791ms

== ⑤ maxmemory 8mb + allkeys-lfu，写 20 万个 key ==
保留 86473 个，淘汰 113527 个，used_memory = 8.00M

== ⑥ 同样的内存压力换成 noeviction ==
换策略时 DBSIZE=86472，之后又成功写入 1 个才撞上限（used_memory=8388784 字节，maxmemory=8388608 字节）
真实报错：OOM command not allowed when used memory > 'maxmemory'.
```

## 每一段在证明什么

| 段 | 真实发生的事 | 生产含义 |
|---|---|---|
| ① | 1 万个 14 字节 key + 32 字节 value 占 1 MB，每条 105 B | key/value 本身之外，每条还背着一份固定结构开销 |
| ② | 同样数据装进 listpack 编码的 hash，每条 46.6 B | 小数据合并进 hash 能省约 2.3 倍；代价是过期/淘汰粒度变粗 |
| ③ | 12 万条带 TTL 与不带 TTL 两组差 3.6 MB | 每条 TTL 有几十字节的固定记账成本，1 亿条就是 GB 量级 |
| ④ | 单次 `HGETALL` 取回 10 万条耗时 20+ ms | 单线程下这 20 ms 里所有请求都在排队（失败路径二） |
| ⑤ | 8 MB 上限写 20 万条，真实淘汰 11.3 万条 | `maxmemory` 是硬上限，策略决定谁走 |
| ⑥ | `noeviction` 下真实报错 `OOM command not allowed…` | 失败路径一：业务侧必须接得住写失败 |

## 慢日志：抓到那条慢命令

正文「单线程模型的两个直接后果」提到的大 hash `HGETALL`，在生产上靠慢日志（SLOWLOG）发现。
下面这段是同一台实例上的真实记录：

```bash
# 造一个 10 万 field 的 hash（value 很短，所以比 ④ 段更快，8.8 ms 而不是 20 ms）
seq 1 100000 | awk '{printf "HSET big f%d v%d\r\n",$1,$1}' | redis-cli -p 6399 --pipe

# 阈值从默认 10000 µs 临时降到 1000 µs，好让这条 8.8 ms 的命令被抓到
redis-cli -p 6399 config set slowlog-log-slower-than 1000
redis-cli -p 6399 slowlog reset
redis-cli -p 6399 hgetall big > /dev/null
redis-cli -p 6399 slowlog get 1
```

真实输出：

```text
1) 1) (integer) 0
   2) (integer) 1797060867
   3) (integer) 8842                # 命令本身耗时 8842 µs
   4) 1) "hgetall"
      2) "big"
   5) "127.0.0.1:51442"
   6) ""
   7) (integer) 2
```

字段依次是编号、时间戳、耗时（µs）、命令与参数、客户端地址。慢日志只计命令执行，不含网络排队。
抓完记得把阈值调回 `10000`、`DEL big`、`slowlog reset`——否则后面演示慢命令时会被这条旧记录干扰。

## 可退

程序跑完自动把实例恢复成 `maxmemory=0` + `noeviction` 并 `FLUSHALL`。中途想手动回滚：

```bash
redis-cli -p 6399 config set maxmemory 0
redis-cli -p 6399 config set maxmemory-policy noeviction
redis-cli -p 6399 flushall
```

## 吞吐基准（redis-benchmark，实例同上）

```bash
redis-benchmark -p 6399 -n 100000 -c 50 -t set
redis-benchmark -p 6399 -n 100000 -c 50 -t get
```

`raw.txt` 末尾收录了一轮真实输出：SET 143,061 rps（p50 = 0.247 ms）、
GET 157,728 rps（p50 = 0.231 ms）。

## 会漂的数字

- ①②③ 的每条字节数受**分配器尺寸档位取整**影响：① 在 95–105 B/key 之间漂，
  ② 在 46–52 B/field 之间漂。
- ③ 的测法是关键的：**必须用「同批 key 带与不带 TTL 两组、各自沉降后再相减」**。
  直接在「写完再逐条 EXPIRE」的窗口里量，会被主字典渐进 rehash 的旧表释放污染
  （我们实测一度读出 14.3 B/条）；用长 key（如 `stat:%09d`）也会偏低，因为长 key
  的基础分配里已有尺寸档位余量，会吸收掉一部分 TTL 元数据的增量。本目录按
  41.5 的口径（12 万条短 key `t:%d`、沉降后 A/B 相减）复测得 30.3 B/条。
- ④ 在 20–35 ms 之间漂（malloc/GC 状态决定）。
- ⑤ 每轮保留数差几千（LFU 采样淘汰有随机性）；⑥ 的报错文本稳定不变。

## 刻意没做的事

- **没有测 Cluster / 主从**：本节只看单实例内部结构；主从与过期传播在 41.5 ⑧ 段。
- **没有验证渐进 rehash 的服务端内部行为**：那部分的量化在原理版
  `tools/examples/41.9-rehash-sim/`，两者互补而非互证。

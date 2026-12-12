# 41.0-redis-basics：不用客户端库，直接对 TCP 说 RESP

[41.0 Redis 上手](../../../v2/L4-组件与技术/41-缓存/41.0-Redis上手.md) 的**原理版**。不依赖任何第三方库，
手写 60 行 RESP 编解码，把「一条命令 = 一次往返」量出来，再对比逐条 / pipeline / MGET 三种发法。

## 跑法

需要 Redis 8.x 与 Go 1.27（只用标准库）。**程序会 `FLUSHDB`，只对一次性实例跑。**

```bash
# 1. 起一台干净实例（端口可按需改，别和别的实验撞）
redis-server --port 6400 --save '' --appendonly no --daemonize yes

# 2. 另开终端
cd tools/examples/41.0-redis-basics
go run .

# 换地址：REDIS_ADDR=127.0.0.1:6400 go run .
```

## 真实输出（Redis 8.10.2 / Go 1.27.1 / macOS Apple M1）

原样输出见 `raw.txt`：

```text
== ① 一条 SET 在网络上就是这串字节 ==
"*3\r\n$3\r\nSET\r\n$8\r\ngreeting\r\n$5\r\nhello\r\n"

SET greeting hello → OK
GET greeting     → hello
GET nosuchkey    → (nil)   ← $-1，客户端库把它翻译成 redis.Nil

== ② 拿 1000 个 key 做同一件事，只改「怎么发」 ==
做法                                  总耗时       折算每条
逐条 GET（1000 次往返）                72.48ms     72.5µs
pipeline（1 次往返）                  1.15ms      1.2µs
MGET 1000 个 key（1 次往返）           0.44ms      0.4µs

往返省下的倍数：62.9x（逐条 / pipeline）
```

## 会漂的数字

- 逐条那行在 72–77 ms 之间漂（同一台机器连跑两次见过 72.48 / 76.75），倍数 63x–73x 都出现过。
  漂的原因是 loopback 单次往返 30–70 µs 受调度影响；**比例稳定在几十倍**，这个结论不漂。
- MGET 那一行 0.4–0.7 ms，取决于 key 数量与字符串长度。
- 程序里 `FLUSHDB` 之后没恢复数据——不要对着有数据的实例跑。

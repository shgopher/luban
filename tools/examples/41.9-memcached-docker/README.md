# 41.9-memcached-docker：真实 Memcached 的最小落地

[41.9 产品 (Redis / Memcached) 与内部结构](../../../v2/L4-组件与技术/41-缓存/41.9-产品与内部结构.md) 生产版里 Memcached 一半的配套记录。

用 Docker 起一个真实的 Memcached 1.6.46，跑通它的文本协议：写入、读取、`gets`/`cas`
（Memcached 处理并发写覆盖的唯一原生手段），并确认线程数与内存上限的真实配置。

## 跑法

需要 Docker：

```bash
docker run --rm -d --name mc41.9 -p 11211:11211 memcached:1.6-alpine
```

Memcached 没有官方 CLI，它的协议就是纯文本，用 `nc` 即可对话。
`set` 后面的四个数是 flags、exptime（秒，`0` = 永不过期）、bytes：

```bash
# 写入并读回；gets 比 get 多回一个 CAS 版本号
printf 'set greeting 0 0 5\r\nhello\r\ngets greeting\r\nquit\r\n' | nc 127.0.0.1 11211

# 拿当前版本号去 cas，成功；拿同一个（旧的）版本号再去，失败
printf "cas greeting 0 0 5 <版本号>\r\nworld\r\nquit\r\n" | nc 127.0.0.1 11211

# 配置与统计
printf 'stats settings\r\nquit\r\n' | nc 127.0.0.1 11211
```

> 早期版本这份记录用的是 `exptime=60`，结果两轮实验之间 key 自己过期了，`get` 只回 `END`。
> 复现实验时用 `0`（永不过期）。

## 真实输出（Memcached 1.6.46 / Docker / macOS Apple M1）

原样输出见 `raw.txt`。`gets` 返回的版本号每次写入 +1，下面这轮是 600018 → 600019：

```text
STORED
VALUE greeting 0 5 600018
hello
END
STORED                                    # cas 600018 → 成功，值改为 world，版本号变 600019
EXISTS                                    # 再拿 600018 去 cas → 失败（已被自己那次写顶掉）
VALUE greeting 0 5 600019
world
END
VERSION 1.6.46
STAT maxbytes 67108864                    # 默认 64 MB 内存上限
STAT num_threads 4                        # 默认 4 线程（按核数），天然吃多核
STAT item_size_max 1048576                # 单条 value 上限 1 MB
```

`cas` 拿旧版本号重试返回 `EXISTS`（「这条已经被别人改过」），这正是正文反模式里
「用 Memcached 存需要原子自增/排行的数据，只能靠客户端 CAS 重试」的实物演示。

## 吞吐基准（main.go，同上容器）

```bash
go run .
```

50 个 goroutine、每连接按 50 条一组流水线发送，先 SET 后 GET 各 10 万条。
真实输出见 `raw-bench.txt`（Memcached 1.6.46 / Docker / Go 1.27.1 / macOS M1）：

```text
GET 100000 次（50 并发 × pipeline 50），吞吐 314320 QPS，单批 p50 = 2.941583ms，连接失败 0
```

## 会漂的数字

- 吞吐在 16 万–31 万 QPS 之间漂（Docker 端口转发与冷启动影响）。结论只需要量级：
  与 Redis 单机实测同处十万量级，快慢不构成选型依据。
- **不加流水线时测出来只有 1.5 万 QPS、p50 ≈ 1.3 ms**——文本协议逐条往返时，
  Docker 端口转发的每请求 RTT 占满耗时，测的是转发器不是 Memcached。压测 Memcached
  必须流水线化，或把服务跑在本机网络上。
- **这份流水线口径不能和正文里 Redis 那两行直接比大小**：`redis-benchmark` 默认
  `-P 1`（一条一条发），要同口径得加 `-P 50`。两边都流水线化之后 Redis 也会升到
  几十万，谁快谁慢取决于机器与测法，不是选型依据。

## 可退

```bash
docker rm -f mc41.9
```

容器是 `--rm` 一次性实例，删除即回滚，宿主机不残留。

## 刻意没做的事

- **没有装多实例**：这里只验证协议、配置事实与单机量级；生产规模的行为以正文引用的
  Facebook 论文（NSDI'13）实测为准，不拿单机容器冒充。
- **没有验证 slab 淘汰行为**（`stats slabs` / 逐出计数），那是 41.5 淘汰策略的客场。

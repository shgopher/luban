# 34.4-optimization：六种优化手段的实测与复现

[34.4 优化手段：缓存 / 异步 / 批处理 / 池化 / 索引 / 并发](../../../v2/L3-质量属性/34-性能/34.4-优化手段.md) 的配套代码。

```bash
cd tools/examples/34.4-optimization

go run .                                                          # 并行、批处理、单飞，输出含耗时
go test -run '^$' -bench 'Make|Pool' -benchmem -benchtime=500ms -count=7
go test -run '^$' -bench 'Counter'   -benchtime=300ms -count=7     # 单锁 / 分片 / 对齐分片 / 原子
go test -run '^$' -bench 'Map'       -benchtime=5x     -count=5   # 纯 CPU 映射：串行 vs 100 并发
go test -run '^$' -bench 'Wait'      -benchtime=3x     -count=5   # 纯等待：串行 vs 100 并发

# 索引节的查询计划（需要 sqlite3）
cd index && sqlite3 orders.db < seed.sql && cd ..
```

环境：Go 1.27.1、Apple M1（8 核）、macOS 15.6、SQLite 3.43.2。
**所有数字都是本机一次会话里的中位数；换机器、换负载会变。正文引用的是下表的数。**

## 一、`go run .`（一组不必看机器的结论）

```text
== 并行 fan-out：3 个下游各 100ms ==
串行：303ms
并行：101ms

单次 sleep(1ms) 实测均值：1.146ms（名义 1ms，偏差会被调用次数放大）

== 批处理：写入 1000 行 ==
逐条插入: 1.217s
批   10 行/批: 173ms  相对逐条 7.0× 单批延迟 1.73ms
批  100 行/批: 68ms   相对逐条 18.0× 单批延迟 6.763ms
批 1000 行/批: 52ms   相对逐条 23.3× 单批延迟 52.23ms

== 批处理的双阈值：发 25 条，靠 maxWait 触发 ==
flush 25 条

== 击穿与单飞：200 个并发请求同一个 key ==
请求数 200，回源 1 次
```

- 串行 303ms 比 300ms 多出的 3ms 是三次 `time.Sleep` 的精度误差；并行 101ms 说明总延迟由最慢的那个决定。
- 批处理两条参考线：模型值 `n×(a+b)` = 1.05s，实测 1.217s。差值来自 `sleep(1ms)` 实测 1.146ms，被 1000 次调用放大成 +146ms；批 1000 只 sleep 一次，所以几乎不偏。
- 单飞（singleflight）的 200 个并发请求只回源 1 次，其余 199 个等这一次的结果。
- 25 条不足 `maxSize=100`，靠 `maxWait=50ms` 触发 flush：没有第二个阈值，这批数据会一直等下去。
- 批处理的耗时每次重跑会在 ±1% 内漂（`sleep` 精度 + 调度抖动），正文引用的是一次具体运行。

## 二、池化：4KB buffer 与 64B 小对象

`-count=7`，取中位数：

| 基准 | ns/op（中位数） | B/op | allocs/op | 单轮波动 |
|---|---|---|---|---|
| `make([]byte, 4096)` | 762.4 | 4096 | 1 | 455 – 998 |
| `sync.Pool` 4KB | 8.56 | 0 | 0 | 8.48 – 8.63 |
| `make([]byte, 64)` | 14.05 | 64 | 1 | 12.2 – 17.5 |
| `sync.Pool` 64B | 8.64 | 0 | 0 | 8.56 – 9.61 |

- 4KB：762 / 8.56 ≈ **89 倍**；64B：14.05 / 8.64 ≈ **1.6 倍**。对象越小，池化越不值。
- `make` 的绝对值跳得厉害（455–998 ns），因为 4KB × 千万次会频繁触发 GC；`sync.Pool` 无分配，几乎不跳。**做池化决策看量级，不要抄绝对值。**

## 三、并发争用：8 goroutine 自增

| 实现 | ns/op（中位数） | 相对单锁 | 单轮波动 |
|---|---|---|---|
| 单个 `sync.Mutex` | 101.5 | 1× | 93.4 – 105.7 |
| 64 分片，未对齐 | 60.8 | 1.7× | 57.3 – 92.5（另一轮 92.5） |
| 64 分片，64 字节对齐 | 5.54 | 18× | 5.04 – 5.68 |
| 64 分片，128 字节对齐 | 3.03 | 33× | 2.98 – 8.22 |
| 单个 `atomic.AddInt64` | 40.6 | 2.5× | 38.9 – 48.7 |

- 分片本身不产生收益：未对齐的 64 个 `sync.Mutex` 挤在相邻缓存行里，成绩和单锁同量级，还会跳。
- 对齐后 18–33 倍。Apple M1 的缓存行是 128 字节，所以 128 对齐比 64 对齐又快 1.8 倍。
- 原子操作只比单锁快 2.5 倍，比 128 对齐的分片慢 13 倍：所有 goroutine 抢同一条缓存行，缓存一致性协议把「无锁」变成了硬件级排队。

## 四、这段循环里有「等」吗

| 场景 | 串行 | 100 并发 | 差距 |
|---|---|---|---|
| 纯 CPU：2 万条结构体映射 | 31.1 µs | 11.53 ms | 并发**慢 371×** |
| 纯等待：200 次各 100µs | 26.4 ms | 0.392 ms | 并发**快 67×** |

- 纯 CPU 那行慢在「2 万个 goroutine 拉起 + 信号量 + 调度」，转换本身只要 31µs。
- 纯等待那行串行 26.4ms 而不是 20ms，因为 `sleep(100µs)` 实测约 130µs；并行后只等两批（100 并发跑 200 个任务），0.392ms ≈ 2 × 130µs + 调度。

## 五、索引：20 万行订单表的查询计划

见 `index/seed.sql`。SQLite 3.43.2 的真实输出：

```text
rows=200000
--- 无索引：全是全表扫描 ---
`--SCAN orders
`--SCAN orders
`--SCAN orders
--- 建索引后 ---
`--SEARCH orders USING INDEX idx_user_created (user_id=? AND created_at>?)
`--SEARCH orders USING COVERING INDEX idx_user_status (user_id=?)
`--SCAN orders                     ← status='paid' 选择性差，优化器放弃索引
`--SCAN orders                     ← 列上套了 date()，索引失效
`--SCAN orders USING INDEX idx_created   ← ORDER BY ... LIMIT 20 走索引顺序
user_id=42 命中 40 行
status=paid 命中 20000 行
```

MySQL 的 `EXPLAIN` 输出格式不同（`type=range`、`rows=`、`Using index`），但判断逻辑一致：**能不能用索引、用了之后扫多少行**。

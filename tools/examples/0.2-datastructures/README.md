# 0.2-datastructures：常用结构，五笔不同的账

[0.2 数据结构选型](../../../v2/内功/0-内功/0.2-数据结构选型.md) 的配套代码。`main.go` 跑六组测量（内存、Top-K、预分配、小表、跳表结构、跳表 vs map），`bench_test.go` 给遍历与队列的 `ns/op`，`cmap/` 用一次真实的崩溃演示并发写 map。

```bash
cd tools/examples/0.2-datastructures
go run .                                         # 六组测量，约 7 秒
go test -run '^$' -bench . -benchmem -count 3    # 遍历 / 队列 / 查找，约 30 秒
cd cmap && go run .                              # 故意 crash，退出码 1
```

环境：go1.27.1 darwin/arm64，Apple M1（8 核），macOS。测量时有并发任务，绝对值会漂 ±20%，倍数关系稳定。`go run` 用 `minOf` 取 5 次最小值；benchmark 用 `-count 3` 取中位。

## 一、100 万条 `{id,score}` 的每元素内存

```text
容器                                   堆内存 MB         B/元素
[]item（连续内存）                           16.0         16.0
container/list（每元素一块）                  64.0         64.0
map[int]int（Swiss table）               37.8         37.8
跳表（p=0.25）                             42.7         42.7
```

`list` 的 64 B 拆开：`Element` = next + prev（16 B）+ `Value any`（16 B）= 32 B，size class 取整到 48 B；`item` 装箱到堆再占 16 B → 64 B。

## 二、Top-100 / 100 万：堆 vs 全量排序

```text
先看 5 条数据、K=3 的小例子：
  放入分数 30 后，堆内数组 = [{1 30}]
  放入分数 10 后，堆内数组 = [{2 10} {1 30}]
  放入分数 50 后，堆内数组 = [{2 10} {1 30} {3 50}]
  放入分数 20 后，堆内数组 = [{4 20} {1 30} {3 50}]
  放入分数 40 后，堆内数组 = [{1 30} {5 40} {3 50}]
  Top-3（从大到小）= [50 40 30]
最小堆   O(n log K)：    0.73 ms，额外内存 O(K)=100 条
全量排序 O(n log n)：  168.10 ms，额外内存 O(n)=1000000 条（拷贝一份）
两者 Top-100 完全一致：true；堆法快 231.6 倍
```

## 三、预分配：slice 与 map 省的东西不一样

```text
写法                                      耗时 ms         堆内存 MB
slice 从 nil 开始 append                    4.33           17.8
slice make([]T, 0, n)                    0.86           16.0
map 从 nil 开始插入                          57.05           42.4
map make(map[int]int, n)                35.88           37.8
slice 提速 5.0 倍；map 提速 1.59 倍
```

slice 不预分配要反复扩容、复制历史元素（0.1 测到 1e6 时人均复制 4.15 次）；map 的扩容是渐进搬组，预分配只省组分配次数和峰值内存。同一句“预分配”，省的不是同一样东西。

## 四、1000 条路由表：map vs 线性扫

```text
建 1000 条 map：    8.54 µs
建表 + 查 1000 次：   14.17 µs（含建表）
线性扫 1000 次：    169.62 µs
```

换算：建一次表 ≈ 8.5 µs，线性扫一次 ≈ 0.17 µs，小表里 map 查一次约 5.6 ns（14.17 − 8.54 = 5.63 µs，再除 1000），所以**同样的表查约 50 次以上，建 map 才回本**（8.54 ÷ (0.1696 − 0.0056) ≈ 52）。每个请求都重建一次 1000 条 map，是最常见的“优化变慢”。

## 五、跳表（16 个 key，p=0.25）

```text
L3  [2 10]
L2  [2 4 6 9 10 13 16]
L1  [1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16]
查 11：命中=true，比较 4 次，下落 3 层
查 17：命中=false，比较 4 次，下落 3 层
```

种子固定（`newSkipList(7, 0.25)`），结构可复现，正文的手算就是对这张表推的。

## 六、100 万 key：跳表 vs map

```text
查 100 万个 key：跳表  657.4 ns/次，map   30.1 ns/次，map 快 21.9 倍（命中 1000000）
按 key 升序读 100 万条：跳表   2.64 ms，map+排序  76.24 ms，跳表快 28.9 倍（校验和 499999500000）
```

查找用随机 key；如果按 key 顺序查，跳表基准只要 78.1 ns/次（对 map 的 30.6 ns 是 2.6 倍）——同一个结构，随机与顺序差 8 倍，差在缓存命中。**跳表不是来替代 map 做等值查询的，是来替代“取出全部 key 再排序”的。**

## 七、benchmark（`-count 3` 中位）

```text
BenchmarkSliceSum1e6-8      	    2472	    500902 ns/op	       0 B/op	       0 allocs/op
BenchmarkListSum1e6-8       	     621	   1943201 ns/op	       0 B/op	       0 allocs/op
BenchmarkMapLookup1e6-8     	      40	  30629297 ns/op	       0 B/op	       0 allocs/op
BenchmarkSkipSearch1e6-8    	      14	  78112262 ns/op	       0 B/op	       0 allocs/op
BenchmarkRingPushPop1e6-8   	     417	   2871836 ns/op	       0 B/op	       0 allocs/op
BenchmarkListPushPop1e6-8   	      51	  34908914 ns/op	64000005 B/op	 2000000 allocs/op
```

折算每元素 / 每次：slice 0.50 ns，list 遍历 1.94 ns（3.9×），map 30.6 ns，跳表（顺序 key）78.1 ns，环形队列 2.87 ns/对，list 队列 34.9 ns/对（12.2×）外加 200 万次分配、64 MB。

## 八、并发写 map：真的会 crash

```bash
cd cmap && go run .
```

```text
fatal error: concurrent map read and map write

goroutine 20 [running]:
internal/runtime/maps.fatal({0x104b99cf5?, 0x0?})
	/opt/homebrew/Cellar/go/1.27.1/libexec/src/runtime/panic.go:1195 +0x20
main.main.func3()
	.../cmap/main.go:30 +0x60
created by main.main in goroutine 1
	.../cmap/main.go:27 +0xfc
exit status 2
```

代码里加了 `defer recover()`，输出里没有「recover 住了」——fatal error 不是 panic，`recover` 不住，deferred 函数也不会跑。这一轮撞上了检测；没撞上时进程活着，但内部结构可能已被写坏，表现是数据丢失或串号。

## 哪些数会漂

- `ns/op` 受机器负载影响，±20% 常见；本机 concurrent 任务多，`slice append` 那组有时 3.8 ms、有时 4.6 ms。
- 堆内存是 `HeapAlloc` 增量，受 size class 与 GC 时机影响，`map` 未预分配时 42–52 MB 都出现过；`B/元素` 取一位小数，别拿来反推结构体布局。
- 跳表 16 key 的层高由固定种子决定，换种子结构就不同；大表的随机查找用 seed 1 的 key 序列。
- benchmark 的跳表查找是**顺序 key**，比正文的随机 key 快 8 倍；引用时带上“随机 / 顺序”。

## 九、交互演示（HTML）

`viz/0.2-structures.html`：数组、链表、哈希、树、堆、跳表六个逐步动画，纯前端、无外部依赖。直接双击用浏览器打开，或用任意静态服务器托管。

- 每个结构 4–6 步，支持「上一步 / 下一步 / 播放 / 重置」和速度切换；
- 键盘 `←` `→` 单步，空格播放/暂停；
- 页面内的图和正文的六张简图一一对应，适合先看动画再读选型。

## 目录

- `main.go` —— 六组测量
- `bench_test.go` —— 遍历 / 队列 / 查找的 `ns/op`
- `cmap/main.go` —— 并发写 map，必崩


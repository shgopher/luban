# 0.3-indexing：二分边界、B+ 树、LSM、倒排

[0.3 查找与索引](../../../v2/内功/0-内功/0.3-查找与索引.md) 的配套代码。`main.go` 跑边界语义、越界 panic、1e7 数据的冷热 6 轮，以及 B+ 树 / LSM / 倒排三个结构演示；`bench_test.go` 给手写二分、`sort.Search`、map、线性扫、中间插入五组测量。

```bash
cd tools/examples/0.3-indexing
go run .                                                          # 约 2 秒
go test -run '^$' -bench 'HandBinary|SortSearch|MapLookup' -benchtime 3000000x -count 3
go test -run '^$' -bench 'LinearScan' -benchtime 300x -count 3
go test -run '^$' -bench 'ShiftMiddle' -benchtime 100x -count 3
```

环境：go1.27.1 darwin/arm64，Apple M1（8 核），macOS。`ns/op` 受负载影响 ±20%，倍数关系稳定；benchmark 取 `-count 3` 的中位。

## 一、边界语义与越界

```text
== ① 边界语义：同一份数据，四种写法给出不同答案 ==
   x lowerBound upperBound sort.SearchInts   buggyEqual     存在
   0          0          0              0           -1      否
   1          0          1              0            0      是
   3          1          4              1            2      是
   4          4          4              4           -1      否
   5          4          5              4            4      是
   8          5          6              5            5      是
   9          6          6              6           -1      否
注：lowerBound 与 sort.SearchInts 都是插入点；还要再判 a[i]==x 才算存在
x=3 出现次数 = upperBound-lowerBound = 3

== ② 越界：把插入点当下标用 ==
a[sort.SearchInts(a,9)] 直接 panic：runtime error: index out of range [6] with length 6
```

## 二、1e7 数据的冷热 6 轮

```text
== ③ 同一份 1e7 数据，连跑 6 轮、每轮 1000 次查询 ==
  轮次        二分 ns/次       map ns/次
   1            715            131
   2            237             30
   3            146             18
   4            144             20
   5            141             17
   6            138             16
校验命中位置一致：二分 4981513，map 4981513
数组本体 80 MB；map 建表额外占 303 MB（30.3 B/条）
```

第一轮是冷态（页表、TLB、cache 全空），后面趋于 140 / 18；缓存效应让同一个算法差 3–7 倍。冷态受系统负载影响，第一轮 0.5–4.5 µs 都出现过。

## 三、benchmark（`-count 3` 中位）

手写二分 / `sort.Search` / map：

```text
BenchmarkHandBinary1e7-8   	 3000000	       123.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkHandBinary1e7-8   	 3000000	       113.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkHandBinary1e7-8   	 3000000	       111.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkSortSearch1e7-8   	 3000000	        87.79 ns/op	       0 B/op	       0 allocs/op
BenchmarkSortSearch1e7-8   	 3000000	        82.82 ns/op	       0 B/op	       0 allocs/op
BenchmarkSortSearch1e7-8   	 3000000	        86.13 ns/op	       0 B/op	       0 allocs/op
BenchmarkMapLookup1e7-8    	 3000000	        11.34 ns/op	       0 B/op	       0 allocs/op
BenchmarkMapLookup1e7-8    	 3000000	        11.29 ns/op	       0 B/op	       0 allocs/op
BenchmarkMapLookup1e7-8    	 3000000	        11.39 ns/op	       0 B/op	       0 allocs/op
```

中位：手写二分 **113.6 ns**、`sort.Search` **86.1 ns**（快 25%）、map **11.3 ns**。

线性扫（每个 op 查一个 key，平均扫 500 万条）：

```text
BenchmarkLinearScan1e7-8   	     300	   1056051 ns/op	       0 B/op	       0 allocs/op
BenchmarkLinearScan1e7-8   	     300	    999819 ns/op	       0 B/op	       0 allocs/op
BenchmarkLinearScan1e7-8   	     300	    997620 ns/op	       0 B/op	       0 allocs/op
```

中位 **1.00 ms**。和二分差约 8800 倍，不是 3 万倍；引用时以本仓库代码与本次输出为准。

中间插入（挪后半段 500 万个 int64 = 40 MB）：

```text
BenchmarkShiftMiddle1e7-8   	     100	   1805085 ns/op	22159.62 MB/s
BenchmarkShiftMiddle1e7-8   	     100	   1754749 ns/op	22795.28 MB/s
BenchmarkShiftMiddle1e7-8   	     100	   1752367 ns/op	22826.27 MB/s
```

中位 **1.75 ms**、约 **22.8 GB/s**（读 + 写共 80 MB 流量）。`B/op` 那一列把 setup 时分配的 80 MB 数组摊到了 `b.N` 上，看 `ns/op` 和 `MB/s` 就好。

## 四、B+ 树：页内多路 + 叶子链表

```text
第 1 层: [12]
第 2 层: [6 10]  [20]
第 3 层: [3 4 5]  [6 7]  [10]  [12 15 17]  [20 25 30]
叶子链表: [3 4 5] -> [6 7] -> [10] -> [12 15 17] -> [20 25 30]
查 7: 命中=true，路径 [12] -> [6 10] -> [6 7]
查 12: 命中=true，路径 [12] -> [20] -> [12 15 17]
范围 [6, 20): [6 7 10 12 15 17]
范围 [10, 26): [10 12 15 17 20 25]
```

最小实现只做插入、查找、范围扫描，不做删除 / 并发 / 磁盘页。注意分隔 key 的语义：`k` 等于分隔 key 时要走右子树，所以下降用 `> k`（upperBound），不是 `>= k`。

## 五、LSM：memtable → SSTable → compaction

```text
写 1,2,3 后： memtable=[]
  SSTable0[1:10 2:20 3:30]
再写 4,5,6 后： memtable=[]
  SSTable0[4:40 5:50 6:60]  SSTable1[1:10 2:20 3:30]
覆盖 2、删除 3、写 7 后： memtable=[]
  SSTable0[2:22 3:-1 7:70]  SSTable1[4:40 5:50 6:60]  SSTable2[1:10 2:20 3:30]
读 2: 22, true（新表覆盖旧值）
读 3: 命中=false（被 tombstone 遮住）
读 5: 50, true（要翻到更老的 SSTable）
范围 [1,8): [{1 10} {2 22} {4 40} {5 50} {6 60} {7 70}]
compaction 后： memtable=[]
  SSTable0[1:10 2:22 4:40 5:50 6:60 7:70]
```

SSTable 用内存里的有序切片表示，不写磁盘；真实 LSM 还要 WAL、布隆过滤器、块缓存和分层 compaction。

## 六、倒排：term → posting list

```text
文档：
  doc0: go map hash table
  doc1: go slice array
  doc2: b+ tree index
  doc3: inverted index search
  doc4: go index range scan
  doc5: sql b+ tree range
词表（term → docID 列表）：
  array    → [1]
  b+       → [2 5]
  go       → [0 1 4]
  hash     → [0]
  index    → [2 3 4]
  inverted → [3]
  map      → [0]
  range    → [4 5]
  scan     → [4]
  search   → [3]
  slice    → [1]
  sql      → [5]
  table    → [0]
  tree     → [2 5]
查 go AND index → [4]
查 b+ AND tree → [2 5]
前缀 in* → [index inverted]
前缀 ra* → [range]
```

建表用空格分词；真实系统还要中文分词、归一化、停用词、位置信息（短语查询）和压缩编码。

## 七、交互演示（HTML）

`viz/0.3-indexing.html`：二分、B+ 树、LSM、倒排、跳表五个逐步动画，纯前端、无外部依赖。直接双击用浏览器打开。

- 每个结构 4–6 步，支持「上一步 / 下一步 / 播放 / 重置」和速度切换；
- 键盘 `←` `→` 单步，空格播放/暂停；
- 跳表动画与 0.2 的版本一致，放在同一页里方便对照。

## 哪些数会漂

- 冷热表是单次运行的真实输出，第一轮受进程状态影响最大；引用时区分 “第一轮” 和 “稳态”，冷态 0.5–4.5 µs 都出现过。
- `sort.Search` 比手写快 25% 是编译器内联的结果，换 Go 版本可能变；但 “标准库至少不慢于手写” 这个结论稳定。
- map 的 303 MB 是 `HeapAlloc` 增量，受 map 实现与 size class 影响；1e7 条 int64→int32 约 30 B/条。
- 线性扫的均值取决于 key 在数组里的分布；这里 keys 均匀铺开，平均扫一半。
- 中间插入只测 `memmove`，不含扩容分配与索引维护；真实写入还要算 WAL / 页分裂。

## 目录

- `main.go` —— 边界语义、panic、冷热 6 轮、内存
- `btree.go` —— B+ 树：插入、分裂、查找、范围
- `lsm.go` —— LSM：memtable、SSTable、读、compaction
- `inverted.go` —— 倒排：建表、AND、前缀
- `bench_test.go` —— 二分 / `sort.Search` / map / 线性扫 / 中间插入
- `viz/0.3-indexing.html` —— 五个结构的交互动画

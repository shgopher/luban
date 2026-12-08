# 0.8-creational：创建型 5 种的最小实现与实测

[0.8 创建型 5 种：单例、工厂、建造者、原型、依赖注入](../../../v2/内功/0-内功/0.8-创建型模式.md) 的配套代码。

正文里出现的每个数字都来自这个目录：单例并发的初始化次数、初始化后读路径的 ns、工厂内联与逃逸的分配、options / Builder 的开销、浅拷贝与深拷贝的行为、容器装配失败的真实报错。代码按「能跑、能改、能量」写，不是示意片段。

## 文件

| 文件 | 对应正文 |
|---|---|
| `singleton.go` | 单例：`sync.Once` 与 `if x == nil` 的对照 |
| `factory.go` | 工厂：返回接口的 `NewStore`、返回具体类型的对照组、注册表版 `Open` |
| `options.go` | 建造者：位置参数 / functional options / 链式 Builder |
| `clone.go` | 原型：`CloneShallow` 与 `Clone` |
| `di.go` | 依赖注入：构造函数注入，加一个只为看清报错的极简容器 |
| `main.go` | 一次性跑完五个演示，打印真实结果 |
| `bench_test.go` | 单例读路径、工厂内联/逃逸、options/Builder 的基准测试 |

## 跑法

```bash
cd tools/examples/0.8-creational
go run .                              # 五个演示的真实输出
go test -bench . -benchmem -count=3   # 所有基准，跑三遍看抖动
go build -gcflags='-m' . 2>&1 | grep factory.go      # 逃逸分析
go test -gcflags='-m' -run XXX . 2>&1 | grep bench_test.go  # 内联后放进基准里的逃逸结论
gofmt -l .    # 无输出
go vet ./...  # 无输出
```

如果 `go build` 报 `operation not permitted` 之类，是 `GOCACHE` 被沙箱拦了，换到可写目录再跑：

```bash
GOCACHE=$(pwd)/.cache go build -gcflags='-m' .
```

## 本次实测输出

`go run .`（go1.27.1 darwin/arm64，Apple M1，GOMAXPROCS=8）：

```text
env: go1.27.1 darwin/arm64 GOMAXPROCS=8

① 单例：1000 个 goroutine 同时起跑，各初始化了几次
  sync.Once：1000 个 goroutine，初始化执行 1 次
  if x == nil：1000 个 goroutine，初始化执行 1000 次

② 工厂：调用方只认 Store，不认 memStore
  NewStore("mem").Get("a") = "1"
  Open("redis") 错误信息：未注册的 store: redis

③ 建造者：不传就走默认值，传了就覆盖
  默认：addr=:9090 timeout=3s retries=0 tls=false tags=[]
  传参：addr=:8080 timeout=5s retries=0 tls=true tags=[blue canary]
  Builder 集中校验：addr 不能为空

④ 原型：改克隆体，看原件有没有跟着变
  浅拷贝后原对象：Tags=[dev] Meta=map[team:growth]
  深拷贝后原对象：Tags=[prod] Meta=map[team:infra]

⑤ 依赖注入：同一份依赖，两种装配方式
  构造函数注入：order ok <nil>
  容器装配失败：provider #1: no provider found for repo
```

`go test -bench . -benchmem -count=3` 的节选（同样的机器，每项取三遍里的最小值；正文表格按最小–最大给区间）：

```text
BenchmarkReadOnce-8                 1000000000    1.144 ns/op    0 B/op   0 allocs/op
BenchmarkReadMutex-8                 80005114   14.530 ns/op    0 B/op   0 allocs/op
BenchmarkReadAtomic-8              1000000000    0.819 ns/op    0 B/op   0 allocs/op
BenchmarkNewStoreLocal-8            63595814   18.990 ns/op    0 B/op   0 allocs/op
BenchmarkNewStoreConcreteLocal-8    63302130   18.960 ns/op    0 B/op   0 allocs/op
BenchmarkNewStoreEscape-8           15019791   79.370 ns/op  344 B/op   3 allocs/op
BenchmarkNewStoreConcreteEscape-8   15282487   79.650 ns/op  344 B/op   3 allocs/op
BenchmarkNewClientArgs-8            90611342   11.790 ns/op   64 B/op   1 allocs/op
BenchmarkNewClientOptions-8         64172836   18.480 ns/op   64 B/op   1 allocs/op
BenchmarkNewClientOptionsTags-8     32112105   37.240 ns/op   96 B/op   2 allocs/op
BenchmarkNewClientOptionsHot-8      29926834   38.630 ns/op   96 B/op   2 allocs/op
BenchmarkNewBuilder-8               96820065   12.050 ns/op   64 B/op   1 allocs/op
BenchmarkNewBuilderNoTags-8         98525880   11.850 ns/op   64 B/op   1 allocs/op
```

完整 39 行结果可以自己跑一遍得到。**会漂的只有 ns/op**：它随机器负载浮动，本机同一份代码三遍能差 5–15%；`B/op` 和 `allocs/op` 是稳定值，可以当结论用。

## 逃逸分析：为什么「内联后 0 分配」

`go test -gcflags='-m' -run XXX .` 里跟工厂有关的两组关键行：

```text
./bench_test.go:51:16: inlining call to NewStore
./bench_test.go:51:16: &memStore{...} does not escape
./bench_test.go:52:20: devirtualizing s.Get to *memStore

./bench_test.go:71:23: inlining call to NewStore
./bench_test.go:71:23: &memStore{...} escapes to heap
```

`bench_test.go:51` 是「结果只在本地用」的基准，`bench_test.go:71` 是把结果赋给包级 `Store` 变量的基准。同样一行 `NewStore("mem")`，一处留在栈上、一处逃到堆上——这就是 0 分配和 3 次分配的分界。

分配拆解（`&memStore{...}` 单独 8 B，加上 map 头 48 B，再加首个桶 288 B）：

```text
&memStore{}                     8.0 B/op   1.0 allocs/op
&memStore{m: map{}}            56.0 B/op   2.0 allocs/op
&memStore{m: {"a":"1"}}       344.0 B/op   3.0 allocs/op
```

## 这份代码没做什么

- 没接真实的数据库、消息队列、配置中心：`fakeDB` 用 `time.Sleep(10ms)` 代表建连，只为把竞争窗口拉宽。
- 没引 dig / fx / wire：正文只给判断，不替读者装依赖；`di.go` 里的 `container` 是 30 行的教学版，用来说明「容器报错长什么样」，不是可用实现。
- 基准里的 `clientSink` / `storeSink` 是故意的：不把结果写出去，编译器会把整个循环删掉，测出来是 0.3 ns 的假数。

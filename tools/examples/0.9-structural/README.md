# 0.9-structural：结构型 7 种的最小实现与实测

[0.9 结构型 7 种：适配器、装饰器、代理、门面、组合、桥接、享元](../../../v2/内功/0-内功/0.9-结构型模式.md) 的配套代码。

正文里的每个数字都来自这个目录：中间件层数、三种适配器、代理命中、享元共享、`sync.Pool` 值 / 指针。代码按「能跑、能改、能量」写，不是示意片段。

## 文件

| 文件 | 对应正文 |
|---|---|
| `decorator.go` | 装饰器：`Chain`、`WithNoop`、`WithCount`、`Tag` |
| `adapter.go` | 适配器：`writerFunc`、`sliceReader`、`joinAdapter` |
| `proxy.go` | 代理：坏代理（吞错）、缓存代理、鉴权代理 |
| `facade.go` | 门面：五个子系统 + `orderFacade.Place` |
| `composite.go` | 组合：`Node` / `file` / `dir` |
| `pipeline.go` | 延伸：管道 `Source` / `Flow` / `Sink`（不是组合模式） |
| `bridge.go` | 桥接：2 种形状 × 2 种渲染 |
| `flyweight.go` | 享元：`glyphFactory` + `placedGlyph` |
| `main.go` | 一次性跑完八个演示，输出按 ①–⑧ 编号 |
| `bench_test.go` | 上述所有数字的基准测试 |

## 跑法

```bash
cd tools/examples/0.9-structural
go run .                              # 八个演示的真实输出
go test -bench . -benchmem -count=3   # 所有基准，跑三遍看抖动
gofmt -l .                            # 无输出
go vet ./...                          # 无输出
```

如果 `go test` 报 `operation not permitted`，是 `GOCACHE` 被沙箱拦了，换到可写目录再跑：

```bash
GOCACHE=$(pwd)/.cache go test -bench . -benchmem -count=3
```

## 本次实测输出

`go run .`（go1.27.1 darwin/arm64，Apple M1，GOMAXPROCS=8）：

```text
env: go1.27.1 darwin/arm64 GOMAXPROCS=8

① 装饰器：接口不变，行为一层层叠上去
   3 次请求后计数=3
   Chain(auth,log)=[auth> log> <log <auth]
   Chain(log,auth)=[log> auth> <auth <log]

② 适配器：接口变了，语义不能变
   writerFunc 只转发：写入 5 字节
   joinAdapter 带转换："GO"
   sliceReader 换接口："a,b,c"

③ 代理：接口不变，但可以替你说「不」
   坏代理（吞错）：value="" err=<nil> ← 调用方以为成功了
   缓存代理：两次 value="v"/"v"，下游调用=1，缓存命中=1
   鉴权代理：guest 被拒 err=proxy: 无权访问，下游调用仍是 1 次
   好代理遇下游失败：err=downstream: connection reset（原样透传）

④ 门面：调用方只调一个方法，不知道后面有五个子系统
   成功：order=pay-1 total=198 stock_left=8 msg=1
   风控拒绝：风控拒绝；库存未动=10

⑤ 组合：容器与叶子实现同一个接口，Size 递归聚合
   / 总大小 12587228 字节（其中 /etc 4316）

⑥ 延伸：管道不是组合，但节点同样只认接口
   链式管道输出：[11 21 31 41 51]
   同一个算子换个组合复用：[10 20]

⑦ 桥接：2 种形状 × 2 种渲染，写成 2 个接口而不是 4 个类型
   (ascii circle r=3) | (ascii rect 4x2)
   <circle r=3/> | <rect width=4 height=2/>

⑧ 享元：共享不可变的内在状态，位置由调用方自己拿
   100000 个字符位置，glyph 实例 3 个，命中 99997 次
```

## 基准

| 基准 | 三次结果 | B/op | allocs/op |
|---|---|---|---|
| `Chain/layers=0` | 2.651 / 2.655 / 2.656 ns | 0 | 0 |
| `Chain/layers=10` | 21.28 / 21.15 / 20.75 ns | 0 | 0 |
| `Chain/layers=20` | 47.76 / 47.74 / 47.70 ns | 0 | 0 |
| `Chain/layers=23` | 52.25 / 52.37 / 52.67 ns | 0 | 0 |
| `Chain/layers=24` | 314.1 / 312.3 / 312.3 ns | 0 | 0 |
| `Chain/layers=40` | 382.0 / 366.9 / 363.1 ns | 0 | 0 |
| `Chain1KB/layers=20` | 414.4 / 397.1 / 402.4 ns | 0 | 0 |
| `Chain1KB/layers=22` | 435.5 / 438.0 / 436.0 ns | 0 | 0 |
| `Chain1KB/layers=23` | 521.4 / 455.4 / 462.6 ns | 0 | 0 |
| `Chain1KB/layers=24` | 736.3 / 744.3 / 802.4 ns | 0 | 0 |
| `Chain1KB/layers=30` | 860.8 / 854.8 / 857.0 ns | 0 | 0 |
| `NestedFunc/layers=20` | 20.36 / 20.61 / 20.64 ns | 0 | 0 |
| `NestedFunc/layers=24` | 33.26 / 43.53 / 34.98 ns | 0 | 0 |
| `NestedFunc/layers=40` | 77.10 / 74.63 / 81.35 ns | 0 | 0 |
| `AdapterWriterFunc` | 2.098 / 2.302 / 2.109 ns | 0 | 0 |
| `AdapterJoin` | 68.16 / 68.44 / 68.03 ns | 32 | 2 |
| `AdapterSliceReader` | 50.66 / 50.52 / 50.43 ns | 24 | 3 |
| `ProxyCacheHit` | 13.96 / 15.62 / 14.03 ns | 0 | 0 |
| `ProxyNoProxy` | 7.149 / 7.305 / 7.270 ns | 0 | 0 |
| `CompositeInterface` | 13145 / 15499 / 12830 ns | 0 | 0 |
| `CompositeConcrete` | 3511 / 3512 / 3502 ns | 0 | 0 |
| `FlyweightGet` | 14.17 / 14.21 / 15.64 ns | 0 | 0 |
| `FlyweightDirect` | 8.597 / 8.689 / 8.659 ns | 24 | 1 |
| `MakeBytes` | 401.2 / 392.3 / 393.2 ns | 4096 | 1 |
| `PoolBytesValue` | 17.83 / 18.04 / 18.47 ns | 24 | 1 |
| `PoolBytesPtr` | 9.764 / 8.623 / 8.494 ns | 0 | 0 |

### 23 → 24 层的跳变

这是 `http.Handler` 链特有的台阶，不是「调用深了就慢」：

- 22 层 51.8 ns、23 层 52.4 ns、24 层 313 ns，约 6 倍，重复三次、两次独立构建都复现；
- 纯函数嵌套 23 层 24.3 ns、24 层 37 ns、40 层 77.7 ns，基本线性，没有台阶；
- 把每层栈帧从 16 B 加到 1 KB：20 层 405 ns、22 层 436 ns、23 层 480 ns、24 层 761 ns、30 层 857 ns。台阶还在 23 → 24 附近，但只剩 1.6 倍——因为每层本身的成本已经被 1 KB 栈帧抬高到约 20 ns，把原来的 2 ns → 10 ns 台阶盖住了。能确定的只有：**台阶不随每层字节数等比放大**。

所以「24 层 × 每层数百字节刚好越过 8 KB 栈」这个解释站不住；我没做进一步归因，正文不把它当阈值。能带走的只有一句：**20 层以内每层约 2 ns，深到 20 层以上先量再说**。

## 会漂的数

- `Chain` 的 ns 随机器、Go 版本、bench 轮次漂 10%–20%；台阶位置在本机（M1 / go1.27.1）稳定在 23 → 24，换机器不保证。
- `ProxyNoProxy` 里的「下游」是内存 map，不是网络；只看代理本身的差值（约 7 ns），不要把它当成真实 RPC 的开销。
- 享元的 `glyph` 只有 24 B，是刻意选的小对象；真实字形数据大得多，省下的内存按「实例数 × 单实例大小」另算。

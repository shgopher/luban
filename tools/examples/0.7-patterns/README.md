# 0.7-patterns：同一需求的三种写法（switch / 函数值 / 接口）实测

[0.7 模式解决的是 "变化点"：23 种模式的 Go 取舍索引](../../../v2/内功/0-内功/0.7-模式解决的是变化点.md) 的配套代码。

正文给了一个需求：按会员档位算结算金额，档位参数（折扣率、满减、门槛）来自配置，运营会加档。这里把同一个需求用三种写法实现，并用基准测试量出「派发」「查表」「逃逸」三笔钱分别是多少。

## 跑法

```bash
cd tools/examples/0.7-patterns
go run .                    # 三种写法结果对账 + 加一档时各写法的反应
go test -bench . -benchmem -count=3   # 派发 / 查表 / 逃逸的成本
```

检查：

```bash
gofmt -l .      # 无输出
go vet ./...    # 无输出
```

## 本次实测输出

`go run .`（go1.27.1 darwin/arm64，Apple M1，GOMAXPROCS=8）：

```text
env: go1.27.1 darwin/arm64 GOMAXPROCS=8

① 同样算 300 元，三种写法必须给出同一个数
  normal if-else=300 funcval=300 iface=300
  vip    if-else=270 funcval=270 iface=270
  svip   if-else=240 funcval=240 iface=240
  promo  if-else=270 funcval=270 iface=270

② 加一档「新人首单 95 折」，只动配置，三种写法各是什么反应
  newbie if-else=300 funcval=285 iface=285
  if-else 那列仍是 300：switch 里没有 newbie 分支，配置加了不生效

③ functional options：不传就走默认值，传了就覆盖
  addr=:9090 timeout=5s maxconns=100 tls=true
  addr=:8080 timeout=5s maxconns=100 tls=false

④ 中间件链：注册顺序 = 执行顺序，进出是反的（洋葱）
  进入 鉴权
  进入 限流
  进入 日志
  命中最终 handler
  离开 日志
  离开 限流
  离开 鉴权
```

② 是这一节真正想说的话：**变化点没被隔离时，改配置不生效，你必须改代码再发版**；函数值和接口两列只是「隔离得多厚」的差别。④ 是「中间件 = 装饰器 + 责任链」的实物：注册顺序就是执行顺序，进出方向相反。

`go test -bench . -benchmem -count=3` 摘录：

```text
BenchmarkSwitch-8          822231072          1.418 ns/op        0 B/op    0 allocs/op
BenchmarkFuncResolved-8    894905905          1.323 ns/op        0 B/op    0 allocs/op
BenchmarkIfaceResolved-8   541640084          2.138 ns/op        0 B/op    0 allocs/op
BenchmarkFuncLookup-8      154305319          8.754 ns/op        0 B/op    0 allocs/op
BenchmarkIfaceLookup-8     146883648          8.134 ns/op        0 B/op    0 allocs/op
BenchmarkIfaceEscape-8     100000000         12.580 ns/op       24 B/op    1 allocs/op
```

`-count=3` 跑三轮的完整区间见正文表格；**区间会漂**，同一台机器不同负载下 ±15% 都正常，只比量级、不比小数点。

## 文件

| 文件 | 内容 |
|---|---|
| `rules.go` | 三种写法：`priceIfElse`（switch）、`ruleFunc` + `buildFuncRules`（函数值）、`Rule` + `rateRule` + `buildIfaceRules`（接口），以及 `NewRule` |
| `options.go` | functional options：`Server`、`Option`、四个 `WithXxx`、`NewServer` |
| `middleware.go` | 中间件：`Middleware`、`WithTrace`、`Chain`（从后往前包） |
| `main.go` | ① 结果对账、② 加一档时各写法动不动代码、③ options 默认值、④ 中间件洋葱顺序 |
| `bench_test.go` | 六个基准：派发本身（Resolved）、派发 + map 查找（Lookup）、每请求新建并逃逸（Escape） |

## 一处需要知道的口径

`BenchmarkIfaceEscape` 的 24 B 来自 `rateRule` 三个 `int` 被装箱到堆上。**如果规则类型是零字段结构体**（`type vipRule struct{}`），装箱指向运行时的 `zerobase`，`allocs/op` 会变成 0——「空结构体实现接口不分配」说的就是这件事。想验证可以把 `NewRule` 换成返回零字段类型再跑一次。

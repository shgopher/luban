# 0.10-behavioral：行为型 11 种的最小实现与实测

[0.10 行为型 11 种：策略、观察者、模板方法、责任链、状态、命令、迭代器、中介者、备忘录、访问者、解释器](../../../v2/内功/0-内功/0.10-行为型模式.md) 的配套代码。

正文里的每个数字都来自这个目录：策略的调用点与构造、观察者的三种背压、迭代器与手写循环、状态机表、访问者的双分派。代码按「能跑、能改、能量」写，不是示意片段。

## 文件

| 文件 | 对应正文 |
|---|---|
| `strategy.go` | 策略：`Rule` + map 注册表 |
| `observer.go` | 观察者：丢弃 / 阻塞 / 合并最新，以及取消泄漏 |
| `template.go` | 模板方法：嵌入的错误写法 + 钩子版本 |
| `chain.go` | 责任链：`Handler` / `Middleware` / `Chain` / `guard` / `silent` |
| `state.go` | 状态：`[4][3]edge` 转移表 + `fire` |
| `command.go` | 命令：`Cmd` + 有上限的 `Queue` |
| `iterator.go` | 迭代器：`Store.All` / `filter` / `count` |
| `mediator.go` | 中介者：`chatHub` 路由 |
| `memento.go` | 备忘录：浅拷贝 vs 深拷贝 |
| `visitor.go` | 访问者：4 种节点 × 2 个操作；旧 type switch 的静默错 |
| `interpreter.go` | 解释器：AST + 词法 + 递归下降 |
| `main.go` | ①–⑫ 十二个演示 |
| `bench_test.go` | 策略复用 / 重建、迭代器 vs 手写循环 |

## 跑法

```bash
cd tools/examples/0.10-behavioral
go run .                              # 十二个演示的真实输出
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

① 策略：一张 map 注册表，算 10000 分
   vip=9000 coupon=8000 未知=10000

② 观察者：1000 条事件、消费者 1ms/条
   丢弃+计数：发布 14µs，收到 8，丢弃 992
   阻塞：发布 1.142s，收到 1000
   合并最新：发布 9µs，收到 1
   监听 ctx 的 100 个订阅者：goroutine 1 → 1
   不监听退出的 100 个：goroutine 1 → 101（泄漏 100 个）

③ 模板方法：嵌入是静默错误，钩子才对
   嵌入版输出：
   base:1,2
   base:3,4
   钩子版：解析并保存 2 行，err=<nil>

④ 责任链：正常、短路、漏终止
   正常：err=<nil> trace=[→auth →trace ←trace ←auth] state=paid total=16000
   短路：err=拒绝：风控未通过 trace=[→guard] state=created
   漏终止：err=<nil> trace=[→silent] state=created（业务没执行）

⑤ 状态：4 个状态、3 个事件，表里没有的边就是非法
   created  --pay  --> paid     err=<nil>
   paid     --ship --> shipped  err=<nil>
   shipped  --close--> closed   err=<nil>
   非法边：illegal: shipped -/-> pay

⑥ 命令：执行 3 条、撤销 2 条，队列上限 3
   执行 add-item:100 total=100 err=<nil>
   执行 add-item:50  total=150 err=<nil>
   执行 coupon:-30   total=120 err=<nil>
   执行 add-item:1   total=120 err=命令队列已满
   撤销 coupon:-30   total=150
   撤销 add-item:50  total=100
   结果：total=100，栈里剩 1 条

⑦ 迭代器：惰性 + 可组合 + 能提前退出
   全量遍历已支付：[A4 A6]
   提前退出：只处理了 A4 就 break

⑧ 中介者：6 个参与者，两两直连 15 条，hub 只连 6 条
   3 次广播，投递 15 次；hub 里的参与者 6 个

⑨ 备忘录：浅拷贝的快照会跟着原对象一起变
   浅拷贝：snapshot.Tags=[prod] snapshot.Meta=map[team:infra]（被污染）
   深拷贝：snapshot.Tags=[dev] snapshot.Meta=map[team:growth]（独立）

⑩ 访问者：4 种节点 × 2 个操作
   访问者：Print=(+ 1 (* 2 3)) Eval=7
   type switch：Print=(+ 1 (* 2 3)) Eval=7
   新节点 Div 用旧 type switch：Print="" Eval=0（静默错）

⑪ 解释器：AST + 递归下降，先跑三条表达式
   1+2*3    = 7
   (1+2)*3  = 9
   x*2+1    = 9
   错误输入 "1+"：表达式意外结束

⑫ 拼起来：状态表 + 责任链 + 迭代器 + 撤销栈
   状态机 created  --pay  --> paid     err=<nil>
   状态机 paid     --ship --> shipped  err=<nil>
   状态机 shipped  --close--> closed   err=<nil>
   链 err=<nil> trace=[→auth →trace ←trace ←auth] state=paid total=16000
   迭代器已支付=[A4 A6]
   撤销栈：执行 3 条、撤销 2 条后 total=100
```

## 基准

| 基准 | 三次结果 | B/op | allocs/op |
|---|---|---|---|
| `IfaceReuse`（接口，构造一次） | 2.207 / 2.233 / 2.156 ns | 0 | 0 |
| `FnReuse`（函数值，构造一次） | 2.186 / 2.163 / 2.397 ns | 0 | 0 |
| `IfacePerCall`（接口，每次重建） | 2.762 / 2.696 / 2.691 ns | 0 | 0 |
| `FnPerCall`（闭包，每次重建） | 7.293 / 7.290 / 8.200 ns | 16 | 1 |
| `SumSeq`（`iter.Seq`，1000） | 336.5 / 337.4 / 335.0 ns | 0 | 0 |
| `SumLoop`（手写循环，1000） | 334.3 / 334.3 / 335.1 ns | 0 | 0 |

## 会漂的数

- 观察者的「发布耗时」漂得最厉害：丢弃策略在 9–50 µs 之间，合并最新在 5–30 µs 之间，取决于调度。正文用的是某一次 `go run .` 的实测值，结论看「收到几条 / 丢弃几条」，不看微秒数。
- 策略的调用点成本在 2.1–2.8 ns 之间漂；`FnPerCall` 的 16 B/1 alloc 是稳定的（闭包捕获 `rate` 导致逃逸）。
- 迭代器的 `SumSeq` / `SumLoop` 差在噪声内（本机 335–337 ns 对 334–335 ns）；换机器可能有一边略快，不要把「慢 20%」当结论。
- `goroutine 1 → 101` 里的 1 是运行时基线，换 Go 版本或加上测试框架会变；看差值 100。

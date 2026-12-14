# 15.8 并发编程模型：可运行示例

对应正文：[15.8 并发编程模型](../../../v2/L0-运行时底座/15-语言运行时/15.8-并发编程模型.md)。

两个独立演示，回答两个不同的问题：

- `principle/` —— 「四种模型它到底怎么动」：同一个计数器，线程+锁、CSP、Actor、数据流四种串行化方式，都得到 4000；先用一段确定交错的账看清丢更新。
- `prod/` —— 「失败时线上出什么事」：一个真 HTTP 服务，把死锁、邮箱爆炸、goroutine 泄漏、有界拒绝四条路径用 curl 跑出来，给出可退开关。

## 跑法

原理版（无外部依赖，Go 1.20+）：

```bash
cd principle
GO111MODULE=off go run main.go
```

生产版（只在本机回环 127.0.0.1:18081 起服务，脚本结束只结束自己启动的 PID，不删任何已有文件）：

```bash
cd prod
OUT=../raw/prod-local.txt bash run.sh
# 需要换端口：ADDR=127.0.0.1:18082 OUT=... bash run.sh
```

## 真实输出

`principle/main.go` 的回显（`raw/principle-local.txt` 与 `raw/principle-remote.txt` 逐字一致）：

```text
两次并发 +1 的交错（A、B 各加一次）:
  A load = 0
  B load = 0   <- B 也读到旧值 0
  A store = 1
  B store = 1  <- 用旧值算，覆盖了 A 的写入
两次 +1 后 counter=1 期望=2 丢了=1

同一个计数器，四种串行化方式 —— 4 worker × 1000 次 +1，期望=4000
模型=Mutex(共享内存+锁) 结果=4000 期望=4000 串行化者=sync.Mutex
模型=CSP(channel交接) 结果=4000 期望=4000 串行化者=owner goroutine
模型=Actor(mailbox) 结果=4000 期望=4000 串行化者=mailbox 消费者
模型=数据流(map-reduce) 结果=4000 期望=4000 串行化者=reduce 求和
```

`prod/run.sh` 的回显（`raw/prod-local.txt` 与 `raw/prod-remote.txt` 逐字一致）：

```text
=== baseline snapshot ===
{"inflight":0,"served":0}

=== 1. deadlock: 互等 channel, 300ms context 可退 ===
deadlock: canceled by context (context deadline exceeded)
 http=200
=== 2. mailbox: 无界邮箱 60 条生产 / 3 条消费 ===
mailbox: produced=60 consumed=3 queued=57 (unbounded)
 http=200
=== 3. leak: 每请求一个永久 goroutine (n=200) ===
leak: spawned=200 goroutine_delta=200 (never exit)
 http=200
=== 4. bounded: 有界槽位 + 200ms 撤销 ===
occupy: slot taken
 http=200
bounded: rejected (context deadline exceeded)
 http=503
release: slot freed
 http=200
bounded: served
 http=200
=== final snapshot ===
{"inflight":0,"served":5}
```

## 环境与浮动说明

- 本机：Go 1.27.1 / darwin arm64；远程：Go 1.24.5 / linux amd64。`principle` 与 `prod` 两份回显两端逐字一致，`go vet` 两端均通过。
- `deadlock` 用 300ms context 超时，`bounded` 用 200ms；超时时长是钉死常量，不随机器浮动。
- `mailbox` 固定生产 60 条、消费 3 条，queued 恒为 57；`leak` 报 goroutine 差值恒为 200，不报随机器浮动的绝对值。
- 远程只在 `/tmp/luban158-verify-20261214/` 新建目录并传源码，未删除任何内容；走公钥 BatchMode，未在文件里写入口令。

# 40.1 可测试性 · 示例区

对应正文：[40.1 可测试性](../../v2/L3-质量属性/40-可维护性/40.1-可测试性.md)。

环境：`go version go1.27.1 darwin/arm64`。所有命令在 `tools/examples/40.1-testability/` 下执行；不需要 MySQL、Redis、Docker，也不需要网络出口（`httptest` 只在本机环回端口监听）。

## 跑法

```bash
cd tools/examples/40.1-testability

# 原理版：纯函数 + 注入时钟 + 注入网关，四个断言
go test -count=1 -v ./principle
go run ./principle

# 生产版：真实 HTTP 服务 + httptest 环回端口，三条路径
go test -count=1 -v ./production

# 失败路径 1：共享 fake 不加锁，-race 报 DATA RACE
go test -count=1 -race ./production

# 可退：CI 机器扛不住竞态检查时，用 -short 跳过
go test -count=1 -short ./production

# 失败路径 2：time.Now() 写死，精确断言必失败
go test -count=1 -v ./fail
```

## 真实输出

`principle` 四个用例都跑在 0.00 秒级，`0.468s` 是编译与链接时间：

```text
=== RUN   TestFee
--- PASS: TestFee (0.00s)
=== RUN   TestPayUsesInjectedClock
--- PASS: TestPayUsesInjectedClock (0.00s)
=== RUN   TestPayPropagatesGatewayError
--- PASS: TestPayPropagatesGatewayError (0.00s)
=== RUN   TestPayRejectsNonPositiveAmount
--- PASS: TestPayRejectsNonPositiveAmount (0.00s)
PASS
ok  	testability/principle	0.468s
```

`go run ./principle`：

```text
PaidOrder: A1001 txn-A1001 1100 2026-10-24T15:00:00Z
实际扣款金额: 1100
```

`production` 三条路径（成功 200、网关 500 → 502、金额 0 → 400 且网关调用 0 次）：

```text
=== RUN   TestSharedFakeWithoutMutex
--- PASS: TestSharedFakeWithoutMutex (0.00s)
=== RUN   TestPayHTTPSuccess
--- PASS: TestPayHTTPSuccess (0.00s)
=== RUN   TestPayHTTPGatewayFailure
--- PASS: TestPayHTTPGatewayFailure (0.00s)
=== RUN   TestPayHTTPRejectsBadAmount
--- PASS: TestPayHTTPRejectsBadAmount (0.00s)
PASS
ok  	testability/production	0.302s
```

`go test -race ./production` 的真实失败摘要（完整回显见 `raw/race.txt`）：

```text
WARNING: DATA RACE
Read at ... by goroutine 10:
  testability/production.(*countingGateway).Charge()
      .../production/race_test.go:12
--- FAIL: TestSharedFakeWithoutMutex (0.00s)
    testing.go:1865: race detected during execution of test
FAIL
```

`go test -short ./production` 跳过竞态用例（本次重跑为 `0.221s`，原记录 `0.216s`）：`--- SKIP: TestSharedFakeWithoutMutex (0.00s)`，`ok testability/production 0.221s`。

`go test -v ./fail` 的真实失败（**时间每次不同**，只证明「精确断言抓得到」）：

```text
=== RUN   TestExactTimeFails
    bad_test.go:12: PaidAt = 2026-12-13 03:44:04.116186 +0800 CST m=+0.001273668, want 2026-10-24 15:00:00 +0000 UTC
--- FAIL: TestExactTimeFails (0.00s)
FAIL
```

完整原始回显在 `raw/`：`principle.txt`、`principle-run.txt`、`production.txt`、`race.txt`、`short.txt`、`fail.txt`。

## 会漂的数

- `ok ... 0.468s / 0.302s / 0.221s`（`-short` 曾测到 `0.216s`）：首次编译、机器负载、`-race` 开关都会改这个数；`--- PASS (0.00s)` 是用例本身，重复跑仍是 0.00s。
- `fail` 里的 `PaidAt` 是当前时间，必然与 `want` 不同，这是设计意图，不是环境故障。
- `httptest` 选的是本机空闲端口，端口值每次不同，正文不引用具体端口。
- `-race` 的输出包含本机绝对路径；正文引用时已折叠成 `.../`。

## 目录说明

- `principle/`：20–40 行量级的最小实现 + 四个测试，回答「它怎么动」。
- `production/`：真实 `net/http` + `httptest` 环回服务 + 失败路径 + 可退，回答「怎么上线」。
- `fail/`：时间写死的反例，用一次真实失败说明为什么「精确值」比「大于 0」有用。

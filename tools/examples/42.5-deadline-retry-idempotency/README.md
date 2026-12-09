# 42.5-deadline-retry-idempotency：真实 gRPC 下的超时、重试与幂等

[42.5 超时、重试与幂等](../../../v2/L4-组件与技术/42-远程调用/42.5-超时重试与幂等.md) 的生产版配套代码。

原理版用纯 `context` 模拟“每跳独立超时 vs deadline 传播”，证明的是逻辑。这一版换成真实组件：两个 gRPC 服务（order → ledger）走 `127.0.0.1` 的 TCP，幂等去重落在真实 Redis 上，重试挂在真实 gRPC 拦截器上。它回答四个问题：

1. 不传播 deadline 时，客户端放弃之后下游还会干多久？
2. `grpc-timeout` 在网线上长什么样，下游拿到的剩余预算准不准？
3. 同一个幂等键重试 3 次，账务会不会扣 3 次？Redis 里留下什么？
4. 三层各重试 3 次，最下游会被调用几次？

## 跑法

需要 Go 1.27、Redis 8.x。示例只用 `demo425:` 前缀的键，不碰别的数据；Redis 用 6390 端口，避免和本机 6379 混在一起。

```bash
cd tools/examples/42.5-deadline-retry-idempotency

# 1. 启一个临时 Redis（没有持久化，跑完可以直接 kill）
redis-server --port 6390 --save '' --appendonly no --daemonize yes

# 2. 跑五个场景
go run .

# 3. 只看网线上的 grpc-timeout（HTTP/2 帧日志）
GODEBUG=http2debug=2 go run . 2>&1 | grep grpc-timeout | head -4

# 4. 单元测试：重试占比上限
go test -v ./...
```

`go run .` 默认连 `127.0.0.1:6390`；要换端口用 `go run . -redis 127.0.0.1:6379`。

依赖：`google.golang.org/grpc v1.67.1`、`google.golang.org/protobuf v1.34.2`、`github.com/redis/go-redis/v9 v9.7.0`。Stub 已提交在 `gen/`，改 proto 才需要重新生成：

```bash
protoc -I proto \
  --go_out=gen --go_opt=paths=source_relative \
  --go-grpc_out=gen --go-grpc_opt=paths=source_relative \
  proto/charge.proto
```

## 真实输出（macOS / Apple M1 / Go 1.27.1 / Redis 8.10.2）

完整原始输出见 [`raw.txt`](raw.txt)，网线头日志见 [`wire.txt`](wire.txt)。

### 场景 1/2：deadline 不传播 vs 传播

```text
=== 场景 1：每跳自己新建 ctx，不传播 deadline ===
[order ] 收到请求 order=order-1 剩余预算=249ms
[order ] 转发给账务：新建 context.Background()+300ms，账务看到的预算=299ms
[ledger] 收到 Charge order=order-1 剩余预算=299ms 幂等键=""
[client] deadline=250ms 实际耗时=250ms 返回码=DeadlineExceeded
[结果] 账务实际扣款=1 次，被取消=0 次，客户端放弃后账务又跑了=53ms  # 多次运行在 50–60ms 之间

=== 场景 2：deadline 随 ctx 传播 ===
[order ] 收到请求 order=order-1 剩余预算=249ms
[order ] 转发给账务：沿用入站 ctx，剩余预算=148ms
[ledger] 收到 Charge order=order-1 剩余预算=147ms 幂等键=""
[ledger] 干活干到一半被 ctx 取消，未扣款：context deadline exceeded
[client] deadline=250ms 实际耗时=251ms 返回码=DeadlineExceeded
[结果] 账务实际扣款=0 次，被取消=1 次，客户端放弃后账务又跑了=0ms
```

网线上的 `grpc-timeout`（单位微秒）：

```text
http2: decoded hpack field header field "grpc-timeout" = "299366u"   # 场景 1：ledger 收到 order 新建的 300ms
http2: decoded hpack field header field "grpc-timeout" = "148010u"   # 场景 2：ledger 收到客户端剩下的 148ms
```

### 场景 3：幂等键端到端（gRPC metadata + Redis）

```text
-- 同一个幂等键调用 3 次（模拟“超时后客户端重试”，网络其实成功了）--
[ledger] 幂等键 idem-order-100 首次扣款成功 charge_id=ch_order-100_1
  第 1 次：charge_id=ch_order-100_1 duplicate=false
  第 2 次：charge_id=ch_order-100_1 duplicate=true
  第 3 次：charge_id=ch_order-100_1 duplicate=true
  账务真实扣款次数=1，幂等键 TTL=24h0m0s
-- 不带幂等键调用 3 次（同一个业务操作，重试变成真扣 3 次）--
  第 1 次：charge_id=ch_order-200_1 duplicate=false
  第 2 次：charge_id=ch_order-200_2 duplicate=false
  第 3 次：charge_id=ch_order-200_3 duplicate=false
  账务真实扣款次数=3
```

### 场景 4：三层重试的放大倍数

```text
  client=3 次 × order→ledger=1 次 × ledger→DB=1 次 → DB 实际被调用 3 次（返回 Unavailable）
  client=3 次 × order→ledger=3 次 × ledger→DB=3 次 → DB 实际被调用 27 次（返回 Unavailable）
```

### 场景 5：重试占比上限

```text
  初始 1000 次请求，ratio=0.1：放行重试 111 次
  校验：111/1111 = 0.0999 < 0.1；再多一次 0.1007 就超线
```

单元测试：

```text
$ go test -v ./...
=== RUN   TestRatioLimiterStopsAt111
--- PASS: TestRatioLimiterStopsAt111 (0.00s)
PASS
ok  	charge425	0.29s
?   	charge425/gen	[no test files]
```

## 代码地图

| 文件 | 看什么 |
|---|---|
| `proto/charge.proto` | 最小接口：幂等键是业务字段，预算不是 |
| `servers.go` | order 的传播/不传播分支；ledger 的取消感知等待、Redis 去重、内部写库重试 |
| `retry.go` | 只重试可重试错误码的拦截器；重试占比 limiter |
| `main.go` | 五个场景的编排与计时 |
| `raw.txt` / `wire.txt` | 本机原始输出，正文引用的数字都来自这里 |

## 边界（这些数字不证明什么）

1. **回环链路**：所有延迟都在 `127.0.0.1` 上，没有跨机房 RTT、没有丢包、没有 TLS。真实环境的 deadline 还要扣掉网络抖动。
2. **失败是注入的**：`x-inject-db-fail` 让写库必然失败，用来数放大倍数；它不是故障演练工具，生产不要留这个开关。
3. **幂等存储是单实例 Redis**：没覆盖主从切换、Redis 不可用、键空间满。生产要么用带持久化的 Redis + 唯一约束兜底，要么把幂等记录和业务数据放进同一个事务边界。
4. **PENDING 占位是简化版**：真实系统还要处理“占位后进程崩溃、PENDING 永不过期”的清理任务。
5. **没有做退避与抖动**：拦截器固定 2ms，只为让放大倍数可数；生产重试必须带指数退避 + 抖动，并受重试预算约束。

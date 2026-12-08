# 42.1-rpc-stub：用真实 gRPC 看 Stub 在做什么

[42.1 RPC 原理与 Stub](../../../v2/L4-组件与技术/42-远程调用/42.1-RPC原理与Stub.md) 的生产版配套代码。

原理版用 `net.Pipe` + 4 字节长度前缀 + JSON，回答“一次调用经过哪七步”。这一版用 `protoc` 生成真实 Stub、走真实 TCP 上的 HTTP/2，回答“生成代码替我们做了什么、它在哪里会坏”。

## 跑法

需要 Go 1.27、protoc 36.x、protoc-gen-go v1.36.3、protoc-gen-go-grpc v1.5.1。

```bash
cd tools/examples/42.1-rpc-stub

# 1. 重新生成 Stub（仓库里已提交生成结果，改 proto 才需要）
protoc -I proto \
  --go_out=gen --go_opt=paths=source_relative \
  --go-grpc_out=gen --go-grpc_opt=paths=source_relative \
  proto/charge.proto

# 2. 跑六个场景（在 127.0.0.1 随机端口起服务，同进程真实 TCP 回环）
go run .

# 3. 只跑服务端，供 grpcurl 做泛化调用
go run . -serve 127.0.0.1:50051
```

依赖：`google.golang.org/grpc v1.67.1`、`google.golang.org/protobuf v1.34.2`。

## 真实输出（本机：macOS / Apple M1 / Go 1.27.1）

```text
== ① 生成 Stub 的真实调用 ==
Charge(order-1, 1999) → charge_id=ch_order-1 amount=1999 deduped=false
单次耗时：0.13 ms
线上字节：200 次共 37490 B → 每次 187 B；protobuf 载荷 请求 20 B + 响应 15 B
每次调用的固定开销约 152 B（HTTP/2 帧头 + HPACK 头 + gRPC 5 B 消息头）

== ② 同一个对象：protobuf vs JSON ==
protobuf 20 B；JSON 69 B（3.5 倍）
JSON：{"order_id":"order-1","amount_cents":1999,"idempotency_key":"idem-1"}

== ③ deadline 传播：客户端 100ms，服务端睡 300ms ==
client err：rpc error: code = DeadlineExceeded desc = context deadline exceeded（耗时 101 ms）
server 侧 ctx.Err()：context deadline exceeded

== ④ 重试 + 预算：服务端前 2 次返回 Unavailable ==
client 共尝试 3 次，最终 err=<nil>，attempt_on_server=3（耗时 93 ms）
不可重试错误（InvalidArgument）：client 只尝试 1 次 → rpc error: code = InvalidArgument desc = amount must be positive

== ⑤ 幂等键：同一个 key 调 2 次 ==
第 1 次 deduped=false charge_id=ch_order-2；第 2 次 deduped=true charge_id=ch_order-2；服务端真正扣款 1 次

== ⑥ 默认 4 MiB 收包上限：发 5 MiB ==
client 尝试 1 次（消息超限被归为不可重试）
err：rpc error: code = ResourceExhausted desc = grpc: received message larger than max (5242885 vs. 4194304)
code=ResourceExhausted（这是服务端默认 4 MiB 收包上限的保护，不是网络错误）

== ⑦ 可观测：request id 跟着 metadata 进到服务端 ==
server 侧读到的 x-request-id：req-7f3a

== ⑧ 服务端视角的连接级统计 ==
上述全部调用共用 1 条 TCP 连接，累计线上字节 105156 B
```

单次耗时是回环链路上的量级（多次运行在 0.1–0.4 ms 之间浮动），不要拿它当生产延迟。

## 分帧实验：2 字节长度前缀会截断

```bash
go test -v -run TestTwoByteLengthPrefixTruncates .
```

```text
=== RUN   TestTwoByteLengthPrefixTruncates
    framing_test.go:20: 写入消息体 70000 字节，2 字节前缀写进去的是 4464
    framing_test.go:24: 读端按前缀只读 4464 字节，缓冲区还剩 65536 字节
    framing_test.go:25: 剩下的字节会被当成下一帧的长度前缀 → 整条连接的消息边界从此错位
    framing_test.go:29: 换成 4 字节前缀：写 70000，读回 70000
--- PASS: TestTwoByteLengthPrefixTruncates (0.00s)
```

## 泛化调用：不发 Stub，也能调

先 `go run . -serve 127.0.0.1:50051`，另开一个终端（grpcurl v1.9.1）：

```bash
grpcurl -plaintext 127.0.0.1:50051 list
grpcurl -plaintext 127.0.0.1:50051 describe charge.v1.ChargeService
grpcurl -plaintext -d '{"order_id":"order-9","amount_cents":1999,"idempotency_key":"idem-9"}' \
  127.0.0.1:50051 charge.v1.ChargeService/Charge
```

```text
$ grpcurl -plaintext 127.0.0.1:50051 list
charge.v1.ChargeService
grpc.reflection.v1.ServerReflection
grpc.reflection.v1alpha.ServerReflection

$ grpcurl -plaintext 127.0.0.1:50051 describe charge.v1.ChargeService
charge.v1.ChargeService is a service:
service ChargeService {
  rpc Charge ( .charge.v1.ChargeRequest ) returns ( .charge.v1.ChargeReply );
  rpc Echo ( .charge.v1.EchoRequest ) returns ( .charge.v1.EchoReply );
  rpc Flaky ( .charge.v1.FlakyRequest ) returns ( .charge.v1.FlakyReply );
  rpc Slow ( .charge.v1.SlowRequest ) returns ( .charge.v1.SlowReply );
}

$ grpcurl -plaintext -d '{"order_id":"order-9","amount_cents":1999,"idempotency_key":"idem-9"}' \
    127.0.0.1:50051 charge.v1.ChargeService/Charge
{
  "chargeId": "ch_order-9",
  "amountCents": "1999"
}

$ # 同一个 idempotency_key 再调一次
{
  "chargeId": "ch_order-9",
  "amountCents": "1999",
  "deduped": true
}
```

## 每个场景在证明什么

| 场景 | 真实发生的事 | 对应的 Stub 职责 |
|---|---|---|
| ① | 200 次调用每次线上 187 B，载荷只占 35 B | Stub 不是零成本：HTTP/2 帧头、HPACK、gRPC 5 B 消息头构成固定开销 |
| ② | 同一个请求 protobuf 20 B、JSON 69 B | 序列化格式决定带宽与 CPU；字段名是主要差量 |
| ③ | 客户端 100ms 返回 DeadlineExceeded，服务端同时看到 ctx 取消 | deadline 是随帧传播的元数据，不是客户端单方面计时 |
| ④ | 客户端尝试 3 次后成功；InvalidArgument 只尝试 1 次 | 重试必须先分类错误，再加预算 |
| ⑤ | 同 key 两次调用只扣款 1 次 | 幂等键必须在第一次尝试前生成，由调用方负责 |
| ⑥ | 5 MiB 消息被服务端以 ResourceExhausted 拒绝，客户端只尝试 1 次 | 4 MiB 是默认上限；消息超限不可重试，批量接口要分页或调大限制 |
| ⑦ | server 读到客户端写入的 x-request-id | trace/request id 必须放进 metadata，跨进程链路才连得上 |
| ⑧ | 全部调用共用 1 条 TCP 连接 | gRPC 默认长连接 + 多路复用，连接数不等于并发数 |

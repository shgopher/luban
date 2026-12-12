# 42.3-grpc-modes：四种流模式 / 流控 / 拦截器的真实 gRPC 示例

[42.3 gRPC（四种模式 / 流控 / 拦截器）](../../../v2/L4-组件与技术/42-远程调用/42.3-gRPC.md) 的生产版配套代码。

四种模式、流控窗口与拦截器都不用内存仿真：服务端与客户端在同一进程里起，但调用走真实 TCP 回环上的 HTTP/2（`grpc.NewServer` + `grpc.NewClient`），Stub 由 `protoc` 从 `proto/flow.proto` 生成。进程内共享的 `atomic` 变量只用来观测「服务端 Send 完成」与「客户端 Recv 完成」的字节差，不参与协议，也不影响窗口行为。

## 版本

本机实测：macOS / Apple M1 / Go 1.27.1 / protoc 36.2 / protoc-gen-go v1.36.3 / protoc-gen-go-grpc v1.5.1 / grpcurl v1.9.3。

依赖钉死在 `go.mod`：`google.golang.org/grpc v1.67.1`、`google.golang.org/protobuf v1.34.2`。

## 单步动画与静态兜底

`animation/` 里有可单步播放的过程动画，数据由 `build.py` 从与 `toy/main.go` 相同的常数生成：

```bash
cd tools/examples/42.3-grpc-modes/animation
python3 build.py        # 重新生成 frames.json / index.html / keyframe-*.svg(.png)
open index.html         # 浏览器直接打开，无需服务器
```

- 两个标签页：四种模式时序（谁在发、哪一侧关流）、窗口在途字节（15 帧 + 手算表）。
- 控制：上一步 / 下一步 / 播放暂停 / 重置 / 速度 0.5× 1× 2×；键盘 ← → 空格 R。
- 静态兜底：`keyframe-window.png/.svg`（第 14 步，send=9、在途 97）、`keyframe-bidi.png/.svg`（客户端 CloseSend）。正文用带 alt 的图片引用它们。
- 三处同源：`toy.txt`、正文手算表、`animation/frames.json` 都是同一组常数（produce=10、consume=3、window=100）。

## 原理版（不依赖 gRPC）

```bash
cd tools/examples/42.3-grpc-modes/toy
go run .
```

只有函数链和整数算术，输出见 [toy.txt](toy.txt)：无流控 5 秒积压 35000 条，窗口 100 时最大在途 97 条。正文的手算表与这段输出逐行对得上。

# 跑法

```bash
cd tools/examples/42.3-grpc-modes

# 重装钉死版本的生成器（仓库已提交 gen/，只有改 proto 才需要）
GOBIN=/tmp/luban-bin go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.3
GOBIN=/tmp/luban-bin go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

# 重新生成 Stub
PATH=/tmp/luban-bin:$PATH protoc -I proto \
  --go_out=gen --go_opt=paths=source_relative \
  --go-grpc_out=gen --go-grpc_opt=paths=source_relative \
  proto/flow.proto

# 跑四组实验（本地随机端口，真实 TCP 回环）
go run .

# 只起服务端，供 grpcurl 调用（另一个终端再执行下面的 grpcurl）
go run . -serve 127.0.0.1:50052
grpcurl -plaintext 127.0.0.1:50052 list
grpcurl -plaintext -H 'x-token: demo' -d '{"seq":7}' 127.0.0.1:50052 flow.v1.FlowService/Ping
grpcurl -plaintext -d '{"seq":7}' 127.0.0.1:50052 flow.v1.FlowService/Ping
```

## 真实输出

`go run .` 的完整回显见 [raw.txt](raw.txt)，grpcurl 回显见 [grpcurl.txt](grpcurl.txt)。关键几行：

```text
== ① 四种模式：同一份 FlowService，四次真实网络调用 ==
Unary      Ping(7) → pong seq=7, err=<nil>
Server流   Download(5 条) → seq=[0 1 2 3 4]，最后一次 Recv 返回 io.EOF
Client流   Upload(5 条) → 半关闭后服务端回 count=5 bytes=25, err=<nil>
双向流     Chat(5 条) → [echo#1:a echo#2:b echo#3:c echo#4:d echo#5:e]，CloseSend 后 Recv 返回 EOF

== ② 流控：160 × 64 KiB，客户端每条停 2 ms，两组初始窗口 ==
窗口 64 KiB：收到 160 条，服务端发完 389 ms，客户端收完 396 ms，在途峰值 128.0 KiB
窗口 4 MiB：收到 160 条，服务端发完 224 ms，客户端收完 375 ms，在途峰值 4096.7 KiB

== ③ 失败路径：业务上限、协议上限、半关闭 ==
单流上限   Upload 发 51 条（限制 50）→ rpc error: code = ResourceExhausted desc = too many chunks in one stream (limit 50)
协议上限   Burst 发 5 MiB → rpc error: code = ResourceExhausted desc = grpc: received message larger than max (5242885 vs. 4194304)
半关闭     Upload 不开口也不关闭，100ms → rpc error: code = DeadlineExceeded desc = context deadline exceeded

== ④ 拦截器顺序：真实 grpc.ChainUnaryInterceptor / ChainStreamInterceptor ==
服务端 A（auth → limit → metrics → handler），不带 token：本次 handler +0，metrics +0
服务端 B（metrics → auth → limit → handler），不带 token：本次 handler +0，metrics +1
服务端 A 的 Chat(stream)：metrics 统计 recv=3 send=3
```

```text
$ grpcurl -plaintext 127.0.0.1:50052 list
flow.v1.FlowService
grpc.reflection.v1.ServerReflection
grpc.reflection.v1alpha.ServerReflection

$ grpcurl -plaintext -H 'x-token: demo' -d '{"seq":7}' 127.0.0.1:50052 flow.v1.FlowService/Ping
{
  "pong": "pong seq=7"
}

$ grpcurl -plaintext -d '{"seq":7}' 127.0.0.1:50052 flow.v1.FlowService/Ping
ERROR:
  Code: Unauthenticated
  Message: missing x-token
```

## 浮动说明

- **稳定的数**：在途峰值（约窗口 + 一条消息）、错误码与错误文案、四种模式收到的序号、`io.EOF` / `CloseSend` 的行为。
- **会漂的数**：耗时（本机多跑在 200–450 ms 区间浮动）、`HeapAlloc`。这些只用来说明量级，不能当基准数据。
- **计数口径**：在途字节 = 服务端 `Send` 成功累加值 − 客户端 `Recv` 成功累加值；两边都用 `5 + proto.Size(chunk)`（gRPC 5 字节消息头 + protobuf 消息体）。它测的是「发出去但应用还没读到」的字节，不是 TCP 缓冲区占用。
- **单进程限制**：服务端和客户端在同一台机器、同一进程内，没有网络丢包、没有真实拥塞；TCP 层队头阻塞、跨机房延迟不在本示例的观测范围内。

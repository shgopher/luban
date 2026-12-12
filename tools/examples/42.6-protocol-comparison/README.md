# 42.6-protocol-comparison：同一笔业务，四种协议的真实实现与实测

[42.6 协议对比（gRPC / Thrift / HTTP）](../../../v2/L4-组件与技术/42-远程调用/42.6-协议对比.md) 的原理版与生产版配套代码。

一笔业务——`CreateOrder`——写四份实现：HTTP/1.1 + JSON、HTTP/2(h2c) + JSON、gRPC（一元 + 客户端流）、Thrift（TBinaryProtocol + TFramedTransport）。同一台机器上跑同一批请求，数**线上真实字节**、量**真实延迟分位**。

- 原理版（`toy/`）：只数编码，不起服务。同一个请求分别编成文本 HTTP/1.1、HPACK 压缩的 HTTP/2 头、protobuf 消息，逐项字节与手算一致。
- 生产版（根目录 `main.go`）：四个真实服务 + 一个延迟注入代理 + 连接字节计数，输出 `raw.txt`。

## 版本

本机实测：macOS / Apple M1 / Go 1.27.1 / protoc（libprotoc 36.2）/ protoc-gen-go v1.36.3 / protoc-gen-go-grpc v1.5.1 / Thrift 编译器 0.20.0（`alpine:3.20` + `apk add thrift`）/ grpcurl dev build。

依赖钉死在 `go.mod`：

| 依赖 | 版本 | 说明 |
|---|---|---|
| `google.golang.org/grpc` | v1.67.1 | gRPC 服务端与客户端 |
| `google.golang.org/protobuf` | v1.34.2 | protobuf 运行时 |
| `golang.org/x/net` | v0.28.0 | `http2` / `hpack` / `h2c` |
| `github.com/apache/thrift/lib/go/thrift` | v0.20.0 | Thrift 运行时（与编译器的配对见下） |

**Thrift 的生成器与运行时必须配对。** 这里用的是官方编译器 0.20.0 生成 Stub、配 `apache/thrift v0.20.0` 运行时。两者错开就会在编译期失败，两种方向都实测过：

- 用第三方生成器 `thriftgo 0.4.5` 生成的 Stub + 0.20 运行时 → `not enough arguments in call to iprot.ReadStructBegin` / `want (context.Context)`（thriftgo 生成的是不带 `context` 的一代；`apache/thrift` 从 0.14 起把 `TProtocol` 的方法改成了带 `ctx` 的签名）；
- 官方 0.20 生成的 Stub + 0.13 运行时 → 同样编译不过，方向相反。

踩坑记录：Docker Hub 上**没有** `apache/thrift` 或 `thrift` 镜像（`docker pull apache/thrift:0.21.0` 的报错是 `not found`，不是凭据问题；本机 `credsStore` 是 `desktopfallback`，匿名拉公共镜像正常）。拿到编译器的可行路径是在 Alpine 里装发行版包：

```bash
docker run --rm -v "$PWD":/data -w /data alpine:3.20 \
  sh -c "apk add --no-cache thrift && thrift --gen go -out /data/thriftgen /data/idl/order.thrift"
```

官方镜像里没有这个二进制，发行版包里才有（Alpine 3.20 是 0.20.0）。

## 原理版：只数编码，不起服务

```bash
cd toy && go run .
```

输出见 [toy.txt](toy.txt)。三种写法逐项相加都是手算能对上的（请求行 26 + 头部 203 + 空行 2 + 正文 55 = 286，见正文的表）：

```
HTTP/1.1 文本：286 字节
HTTP/2 + JSON：第一条 188，第二条起 81
gRPC：第一条 201，第二条起 53
```

HPACK 部分用的是官方 `golang.org/x/net/http2/hpack` 编码器，不是估算值；protobuf 部分用 `proto.Marshal` 真实编码，再套 5 字节 gRPC 帧头。

## 生产版：四个服务 + 延迟注入代理 + 字节计数

```bash
cd tools/examples/42.6-protocol-comparison
go run .            # 完整矩阵，输出见 raw.txt
go run . -n 200     # 小样本试跑
go run . -rtt 40ms  # 换一个往返时延
```

每个场景跑 `-n` 条请求，输出列：总耗时、P50、P99、字节/请求、失败数。

跑完还会单独打一段「并发上限 vs 总耗时」（HTTP/2 单连接、300 条、RTT 20ms，并发取 6/20/50/100）：并发只改总耗时，不改单请求延迟——这也是判断「QPS 上不去是排队还是服务端不行」的依据。

### 延迟注入代理

回环上 RTT 接近 0，协议差异会被抹平——所以实验里每条连接都经过一个 Go 写的 TCP 代理（`delayProxy`），它给每个包加单程延迟 `rtt/2`：包按「读到的时刻 + d」发出，多个包可以同时在路上，不人为串行。这是**近似**：真实网络的丢包、乱序、抖动、带宽上限都没有复现。

### 字节计数口径

`countConn` 包在客户端真实连接外面，统计读+写的全部字节（含建连后的协议开销与响应体），除以请求数。所以「字节/请求」= 请求 + 响应 + 摊销的握手；与 `toy.txt` 的单向请求字节不是同一口径（366 vs 286），两处不能相减。

## 服务的形状与手工验法

```bash
go run . -serve      # 固定端口：18081 HTTP/1.1、18082 HTTP/2(h2c)、18083 gRPC、18084 Thrift
```

另一终端：

```bash
# HTTP/1.1
curl -s --noproxy '*' -i -X POST -H 'content-type: application/json' \
  -d '{"sku":"sku-9","qty":2}' http://127.0.0.1:18081/v1/orders

# HTTP/2（prior knowledge，明文）
curl -s --noproxy '*' --http2-prior-knowledge -i -X POST -H 'content-type: application/json' \
  -d '{"sku":"sku-9","qty":2}' http://127.0.0.1:18082/v1/orders

# gRPC：服务端开了反射，不用 .proto 也能列方法、发请求
grpcurl -plaintext 127.0.0.1:18083 list
grpcurl -plaintext -d '{"sku":"sku-9","qty":2,"trace_id":"7f3a"}' \
  127.0.0.1:18083 order.v1.OrderService/CreateOrder
```

真实回显见 [curl.txt](curl.txt) 与 [grpcurl.txt](grpcurl.txt)。

### 双栈 + 一次调用切协议（可回滚）

```bash
go run . -call http   -addr 127.0.0.1:18081
go run . -call grpc   -addr 127.0.0.1:18083
go run . -call thrift -addr 127.0.0.1:18084
go run . -call grpc   -addr 127.0.0.1:18081   # 故意指错协议，看真实报错
```

回显见 [oneshot.txt](oneshot.txt)。业务实现只有一份（`handle` / `grpcSrv` / `thriftSrv` 都返回 `o-<sku>` 与 `qty*999`），换协议只换客户端——这就是灰度期间「一条命令切回去」的样子。

## 失败路径（实测）

1. **协议栈对不上**：gRPC 客户端指到只讲 HTTP/1.1 的端口，客户端读回来的不是 HTTP/2 帧，直接失败：
   `rpc error: code = Unavailable desc = ... "error reading server preface: http2: frame too large"`
2. **多路复用遇到串行下游**：HTTP/2 单连接塞 100 路，服务端处理加一把锁（1 ms/请求），总耗时 350 ms 级、P99 115 ms 级——多路复用不解决服务端排队。

## 重生成 Stub

```bash
# protobuf（仓库已提交 gen/，只有改 proto 才需要）
GOBIN=/tmp/luban-bin go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.3
GOBIN=/tmp/luban-bin go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
PATH=/tmp/luban-bin:$PATH protoc -I proto \
  --go_out=gen --go_opt=paths=source_relative \
  --go-grpc_out=gen --go-grpc_opt=paths=source_relative proto/order.proto

# Thrift（仓库已提交 thriftgen/；用官方编译器 0.20.0，改 idl 才需要）
mkdir -p thriftgen
docker run --rm -v "$PWD":/data -w /data alpine:3.20 \
  sh -c "apk add --no-cache thrift && thrift --gen go -out /data/thriftgen /data/idl/order.thrift"
# 不要换成 thriftgo 0.4.5：它生成的 Stub 不带 context，与 v0.20.0 运行时编译不过
```

## 输出留存

| 文件 | 内容 |
|---|---|
| [toy.txt](toy.txt) | 原理版：三种编码的逐项字节 |
| [raw.txt](raw.txt) | 生产版：两轮完整矩阵（看波动） |
| [curl.txt](curl.txt) | HTTP/1.1 与 HTTP/2 的真实响应头与响应体 |
| [grpcurl.txt](grpcurl.txt) | gRPC 反射列方法与真实调用 |
| [oneshot.txt](oneshot.txt) | 三条路各调一次 + 指错协议的真实报错 |
| [serve.txt](serve.txt) | `-serve` 启动时打印的四个端口与方法 |

## 这些数会漂

- 回环上的总耗时是毫秒级，进程调度、端口复用、Go runtime 预热都会让它上下浮动 2–3 倍；**结论只看数量级与相对关系**。
- RTT 场景的数字由 `-rtt` 决定，换机器不会变（延迟是注入的），但 CPU 慢会抬高每请求的服务时间。
- 字节/请求与 CPU、网卡无关，是这一组里最稳的数字。

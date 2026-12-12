# 42.0 生产版：Ubuntu 上的最小 gRPC 服务

对应节：[42.0 gRPC 上手：proto3、protoc 与最小服务](../../../v2/L4-组件与技术/42-远程调用/42.0-gRPC上手.md)。

这一目录把一份 `.proto` 变成 systemd 管理的真实进程，再用 Go Stub 和 grpcurl 两条路调用它，最后跑四条失败路径并清理现场。

## 环境

- Ubuntu 24.04.1 LTS，x86_64（实测机器内核 6.8.0-48-generic）
- Go 1.27.1
- protoc 36.2（libprotoc 36.2）
- grpcurl v1.9.4
- protoc-gen-go v1.36.3
- protoc-gen-go-grpc v1.5.1
- `google.golang.org/grpc` v1.67.1，`google.golang.org/protobuf` v1.36.3

## 一条命令起环境

```bash
cd tools/examples/42.0-grpc-minimal
sudo bash setup.sh
```

`setup.sh` 下载并解压固定版本的 Go、protoc、grpcurl，再用 `go install ...@版本` 装两个 protoc 插件。它按 root 运行，会把 Go 放到 `/opt/go1.27.1`，protoc 和 grpcurl 放到 `/usr/local`。

## 跑法

```bash
cd tools/examples/42.0-grpc-minimal
sudo bash run.sh
```

`run.sh` 会安装 `/etc/systemd/system/hello-grpc.service`、监听 `127.0.0.1:50051`，跑完后停服务、取消自启、删除单元文件。它占用 50051 和 50053 端口；跑之前确认这两个端口空闲。脚本里的 `hello-grpc.service` 模板会把路径替换成脚本所在目录，所以 clone 到别处也能跑。

## 真实输出

完整回显见 `raw.txt`。关键几行：

```text
$ systemctl is-active hello-grpc
active
$ grpcurl -plaintext 127.0.0.1:50051 list
grpc.reflection.v1.ServerReflection
grpc.reflection.v1alpha.ServerReflection
hello.v1.Greeter
$ grpcurl -plaintext -d '{"name":"Ada"}' 127.0.0.1:50051 hello.v1.Greeter/SayHello
{
  "message": "Hello, Ada"
}
$ ./bin/hello-client -name Ada
reply="Hello, Ada"
$ ./bin/hello-client -name ""
err=rpc error: code = InvalidArgument desc = name 不能为空
$ ./bin/hello-client -name slow -timeout 500ms
err=rpc error: code = DeadlineExceeded desc = context deadline exceeded
$ systemctl is-active hello-grpc
inactive
```

## 会漂的部分

`systemctl status` 里的时间戳、PID、内存和 CPU 每次都不同；停机再启动的日志行也随运行时刻变化。状态码、错误文字、服务名、方法名和 protobuf 字段编号是稳定的，正文引用的是这些稳定部分。

## 安全说明

示例只监听回环地址，用 `-plaintext` 传明文，仅适合本机实验。跨主机部署要把 `-addr` 改到具体网卡地址并启用 TLS；不要在公网上直接开明文端口。服务没有默认密码，也没有管理接口。

## 文件

- `proto/hello.proto`：接口合同。
- `gen/`：protoc 生成的消息代码和服务端/客户端 Stub。
- `server/main.go`：服务端实现，含空名字拒绝和 `slow` 延迟。
- `client/main.go`：带 deadline 的 Go 客户端。
- `hello-grpc.service`：systemd 单元模板。
- `setup.sh`：固定版本安装脚本。
- `run.sh`：启、连、验、失败路径、退的完整复跑脚本。
- `raw.txt`：远程 Linux 机器上的原始回显。

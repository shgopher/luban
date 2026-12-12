# 42.0 原理版：proto3 写出的字节

对应节：[42.0 gRPC 上手：proto3、protoc 与最小服务](../../../v2/L4-组件与技术/42-远程调用/42.0-gRPC上手.md)。

这一目录只做一件事：把 `.proto` 里的 `HelloRequest{Name: "Ada"}` 编成 protobuf 字节，再解回结构体。它不启 gRPC 服务，也不需要网络。

## 环境

- Ubuntu 24.04.1 LTS，x86_64
- Go 1.27.1
- protoc 36.2（libprotoc 36.2）
- protoc-gen-go v1.36.3
- `google.golang.org/protobuf` v1.36.3

安装工具用生产版目录里的脚本：

```bash
cd tools/examples/42.0-grpc-minimal
sudo bash setup.sh
```

## 跑法

```bash
cd tools/examples/42.0-grpc-wire
bash run.sh
```

`run.sh` 做三件事：打印 protoc 版本、生成 `gen/hello.pb.go`、运行 `go run .`。生成文件已经入库，不重新生成也能直接跑。

## 真实输出

完整回显见 `raw.txt`，关键几行：

```text
$ go run .
name="Ada" bytes=0a 03 41 64 61 (5 bytes)
roundtrip="Ada"
name="" bytes=(0 bytes)
roundtrip=""
```

`0a` 是字段 1、类型 2 的标签；`03` 是字符串长度；`41 64 61` 是 ASCII 的 `Ada`。空字符串在 proto3 里不写字节，所以是 0 字节。

## 会漂的部分

这四行输出是确定性的：字段编号、ASCII 编码和 proto3 默认值规则都不随机器变化。 protoc 版本行会随重新生成变化，本目录按 36.2 固定。

## 文件

- `proto/hello.proto`：只含消息定义的最小合同。
- `gen/hello.pb.go`：protoc 生成的消息代码，不要手改。
- `main.go`：编码、打印、解码的 29 行程序。
- `run.sh`：一条命令复跑。
- `raw.txt`：远程 Linux 机器上的原始回显。

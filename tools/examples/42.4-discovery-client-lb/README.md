# 42.4 服务发现与客户端负载均衡：可复跑示例

对应正文：[42.4 服务发现与客户端负载均衡](../../../v2/L4-组件与技术/42-远程调用/42.4-服务发现与客户端负载均衡.md)。

两套真实注册中心 + 真实 gRPC：

- **etcd v3.5.16**（本地二进制）：租约 8 秒 + KeepAlive + Watch；`SIGTERM` 反注册，`SIGKILL` 等租约到期。
- **Consul v1.20.5**（Docker 镜像 `hashicorp/consul:1.20.5`）：HTTP API 注册 + TTL 检查 + blocking query；进程被杀后不再上报 TTL，8 秒后被摘除。
- 客户端用 gRPC v1.67.1 自定义 resolver + balancer，实现 P2C + 延迟/成功率 EWMA 反馈；对照组是 gRPC 内置 `round_robin`。

## 版本与环境

- Go 1.27.1 / macOS arm64（Apple M1）
- etcd 3.5.16：`https://github.com/etcd-io/etcd/releases/download/v3.5.16/etcd-v3.5.16-darwin-arm64.zip`
- Consul 1.20.5：`docker.m.daocloud.io/hashicorp/consul:1.20.5`（其它镜像源用 `hashicorp/consul:1.20.5`）
- `protoc` 生成代码：`protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/orders.proto`

## 跑法

```bash
cd tools/examples/42.4-discovery-client-lb
protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/orders.proto

# 1) etcd 全套场景（约 30 秒）
curl -sL -o /tmp/etcd.zip https://github.com/etcd-io/etcd/releases/download/v3.5.16/etcd-v3.5.16-darwin-arm64.zip
unzip -oq /tmp/etcd.zip -d /tmp/luban424-bin
ETCD_BIN=/tmp/luban424-bin/etcd-v3.5.16-darwin-arm64/etcd go run ./cmd/verify

# 2) Consul 第二套实现（约 20 秒）
go run ./cmd/verify consul
```

`cmd/verify` 自己拉起/清理注册中心与服务进程，脚本结束时会杀掉所有子进程并删除容器；端口占用：2379/2380（etcd）、8500（Consul）、18081–18083（服务）。

手工探针：

```bash
go run ./cmd/client -registry etcd -mode list
go run ./cmd/client -registry etcd -mode load -policy p2c -n 100
go run ./cmd/client -registry consul -mode stream -n 100
```

## 输出与浮动说明

原始回显在 [`raw.txt`](raw.txt)。会漂的数字：p50/p99、慢节点被选中的具体次数、stream 落到哪个实例；`ok/failed`、视图里的地址数量、租约到期前后的视图变化是稳定结论。

## 本示例刻意保留的两个坑

1. **健康检查的网络命名空间**：Consul 跑在容器里时，写 `TCP=127.0.0.1:18081` 检查的是容器自己。这里改成服务进程每 2 秒主动 `PUT /v1/agent/check/pass/...` 的 TTL 检查，避开容器到宿主端口的网络差异。
2. **自定义 Balancer 必须发布 picker**：`UpdateSubConnState` 里要调用 `cc.UpdateState(balancer.State{ConnectivityState: Ready, Picker: p})`。只维护 `ready` 列表而不发 picker，gRPC 仍用默认的“无可用连接”picker，所有请求都会立即失败。

## 文件

- `proto/orders.proto` + `proto/*.pb.go`：一元调用 `Get` 与长流 `Chat`。
- `registry/etcd.go`、`registry/consul.go`：两套真实注册中心实现。
- `balancer/p2c.go`：P2C + EWMA（常数沿用 go-zero v1.9.2，源注释标为 Finagle 默认值）。
- `balancer/resolver.go`：把发现到的地址推给 gRPC。
- `client/client.go`：视图刷新、stale-while-error、压测与流测试。
- `cmd/server`、`cmd/client`、`cmd/verify`：提供者、手工探针、一键复跑。

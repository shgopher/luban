# 30.8 服务路由 · 示例区

对应正文：[30.8 服务路由](../../../v2/L2-架构风格/30-微服务/30.8-服务路由.md)。

两层演示各有完整源码，均可独立跑：

- **原理版** `principle/main.go`：纯 Go 标准库（`path.Match`）把六条条件路由规则跑出来，不依赖 Redis / 任何组件。`go run main.go`。
- **生产版** `production/main.go`：纯 Go 标准库 RESP 客户端从 Redis 7.4.1 读规则并过滤节点，含热加载、连不上 / 空右侧 / 规则缺失三条失败路径和 `-local-fallback` 可退。

## 跑法

### 原理版（本机即可）

```bash
cd principle
go run main.go        # 打印候选集合 + 六条规则各自的过滤结果
go vet main.go
```

输出见 `raw/principle-local.txt`（macOS arm64 / Go 1.27.1）。同一份源码在 Linux amd64 / Go 1.24.5 逐字一致。

### 生产版（需要 Redis）

```bash
# 起一个 Redis（端口 56388；只创建，不删除既有容器）
docker run -d --name luban308-redis -p 56388:6379 redis:7.4.1-alpine

cd production
go run . -addr 127.0.0.1:56388 -seed              # 写入默认规则（键前缀 route:30.8:，只写不删）
go run . -addr 127.0.0.1:56388                    # 读规则并路由
go run . -addr 127.0.0.1:56388 -hot               # 热加载：读一次->改规则->再读
go run . -addr 127.0.0.1:56388 -case=empty-right   # 失败路径②：空右侧全禁
go run . -addr 127.0.0.1:56388 -case=missing       # 失败路径③：规则缺失
go run . -addr 127.0.0.1:1                         # 失败路径①：连不上
go run . -addr 127.0.0.1:1 -local-fallback         # 可退：本地兜底规则
```

真实回显见 `raw/production-linux.txt`（Ubuntu 24.04 / Linux 6.8 / Go 1.24.5，host 映射 56388）与 `raw/production-failures-local.txt`（本机连不上 + 可退）。

## 原始输出

- `raw/principle-local.txt`：原理版六条规则。
- `raw/production-linux.txt`：生产版 seed / 正常 / 热加载 / 空右侧 / 缺失 / 恢复，逐字回显。
- `raw/production-failures-local.txt`：本机连不上配置中心与 `-local-fallback` 兜底。

## 浮动说明

- 节点列表、规则文本是固定的，候选集合输出**逐字稳定**；不依赖时间、随机数、机器性能。
- `-hot` 两次读取之间只是一次 `SET`，真实配置中心是秒级推送/长轮询；这里用「改完立刻再读」复现语义，不测延迟绝对值。
- 空右侧规则只对左侧条件匹配的消费者生效：回显里 `bj-web`（172.22.3.10）被全禁，`out-api` 不匹配左侧所以放行——这不是 bug，是条件路由的短路语义。

## 远程资源说明

远程 `root@189.24.91.75` 上只**新建**了容器 `luban308-redis`（redis:7.4.1-alpine，宿主端口 56388）与键 `route:30.8:rules`，并写入规则；未删除、停止或改动任何既有容器、镜像、文件与数据。二进制 `/tmp/luban308-prod` 为本示例交叉编译产物。

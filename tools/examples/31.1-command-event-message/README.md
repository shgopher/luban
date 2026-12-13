# 31.1 事件、命令、消息：两层演示

对应节：[31.1 事件、命令、消息](../../v2/L2-架构风格/31-事件驱动/31.1-事件命令与消息.md)。

两层分别是：

1. **原理版** `main.go`：只用 Go 标准库，把命令的「接受 / 拒绝 / 幂等重放」和事件的「广播 / 失败入死信」跑一遍。
2. **生产版** `verify.sh`：真实 Redis Streams（Docker 镜像钉在 `redis:7.4.1-alpine`）上验证点对点、广播、重复提交、坏消息与回放；脚本只创建 stream / group / key，不删除远程对象。

## 怎么跑

```bash
# 原理版：本机或远程 Linux 均可
cd tools/examples/31.1-command-event-message
GO111MODULE=off go run main.go

# 生产版：需要 Docker；脚本会在本机创建名为 luban31-redis 的容器并复用它
bash verify.sh
```

远程验证环境：Ubuntu 24.04.1 LTS、Go 1.24.5 linux/amd64、Docker 29.10.2、`redis:7.4.1-alpine`（Digest `sha256:c1e88455c85225310bbea54816e9c3f4b5295815e6dbf80c34d40afc6df28275`）。远程验证文件放在 `/root/luban-verify/31.1/`，容器 `luban31-redis` 保留运行，未按项目规则删除任何远程对象。

## 真实回显

`main.go` 在远程 Linux 上的输出（正文手算表逐行对得上）：

```text
command c-1 key=req-42 -> ok=true reason=accepted receipt=pay-c-1
command c-1 key=req-42 -> ok=true reason=duplicate-of-first-result receipt=pay-c-1
command c-2 key=req-43 -> ok=false reason=rejected: amount-must-be-positive receipt=
envelope id=e-1 type=OrderPlaced version=1 payload={ID:e-1 Type:OrderPlaced CausationID:c-1 Amount:99}
event e-1 -> inventory: reserved
dlq=[e-1→points-service-unavailable]
```

`verify.sh` 的完整回显见 `raw.txt`。关键几行：

```text
redis_version=7.4.1
prefix=demo1797141530
XADD command id=1797141531422-0
SETNX first=1
SETNX retry=0
--- points-svc ---
1797141532505-0
--- XPENDING before ---
2
--- XPENDING after ---
1
```

## 会浮动的部分

- Redis 自动生成的消息 ID 前缀是毫秒时间戳，每次运行都不同；正文只引用同一条消息在两组里的 ID 相同这一事实，不依赖具体数字。
- `prefix=demo$(date +%s)` 每次不同，用来避免和旧数据撞名；脚本不删除旧 stream。
- 积分服务的失败是脚本里故意设置的固定失败，不是 Redis 自己抽风；正文已写明这是为了看清「事件不能拒绝，只能补偿」。

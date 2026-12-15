# 12.7 生产版：Redis 7.4.1 上的三种控制面形态

对应正文：[12.7 集中式与非集中式](../../../v2/L0-运行时底座/12-集群资源调度/12.7-集中式与非集中式.md)

## 这段代码证明什么

同一个任务「分配全局唯一序号」，在三种控制面形态下的真实表现：

| 形态 | 接法 | 实测结论 |
|---|---|---|
| 集中式 | 4 worker 共用一个 Redis key，标准库手写 RESP 发 `INCR` | 100 个序号全唯一；停 Redis 后 `acquired=0 err=connection-refused exit=2` |
| 非集中式 | 4 节点按 nodeID 前缀在本地生成，不访问 Redis | nodeID 唯一时 100 个全唯一；故意撞一个 nodeID 后 `unique=75 dup=25` |
| 混合分片 | 90 个 key 按 `%3` 分到 3 个 Redis | 正常 `ok=90 fail=0`；停一片后 `ok=60 fail=30`，故障域缩到一片 |

## 前置与版本

- Docker 29.9.2（本机 / macOS Apple M1）与 29.10.2（远程 / Ubuntu 24.04.1），镜像 `redis:7.4.1`。
- Go 1.27.1（本机）与 1.24.5（远程），两端 `go build -o /tmp/luban127-bin .` 后跑同一个二进制。
- 端口：16379 集中式，16380/16381/16382 三个分片。脚本只启动和停止自己创建的 `luban127-*` 容器，不碰既有资源。

## 跑法

```bash
cd tools/examples/12.7-controlplane/prod
bash run.sh          # 自动启动 4 个 Redis 容器，跑完正常路径、两条失败路径与可退
```

## 真实输出（两端逐字一致，sha1 `2b0e5c50…`）

```text
=== 生产版：Redis 7.4.1 上的三种控制面 ===
redis ready: central=16379 shard1=16380 shard2=16381 shard3=16382
--- 路径1：集中式正常（一个 Redis 分配 100 个序号） ---
central workers=4 per=25 acquired=100 unique=100 dup=0
--- 路径2：非集中式正常（4 节点各自分配，nodeID 唯一） ---
local workers=4 per=25 total=100 unique=100 dup=0
--- 路径3：非集中式冲突（两个节点用了同一个 nodeID） ---
local-collision nodes=4 per=25 total=100 unique=75 dup=25
--- 路径4：混合分片正常（90 个 key 分到 3 个 Redis） ---
sharded keys=90 shards=3 ok=90 fail=0
--- 失败路径A：停掉集中式 Redis，集中式全灭 ---
central workers=4 per=25 acquired=0 err=connection-refused
exit=2
--- 失败路径B：停掉一个分片，仅该片失败 ---
sharded keys=90 shards=3 ok=60 fail=30
--- 可退：重启 Redis，集中式与分片恢复 ---
central workers=4 per=25 acquired=100 unique=100 dup=0
sharded keys=90 shards=3 ok=90 fail=0
```

原始回显：[raw/local.txt](raw/local.txt)、[raw/remote.txt](raw/remote.txt)。

## 浮动说明

- 容器状态行（Up X minutes）随运行时长变化，不进对拍文件。
- `go run` 的 `exit status 2` 与 stdout 交错位置会漂移，脚本先 `go build` 成二进制再跑，消除交错。
- 原始网络错误串带 IP 与超时时长，跨机器不一致；程序先归类为 `connection-refused` / `timeout` / `redis-error` 再打印。

## 边界

- 单实例 Redis 无副本与选主；生产要配 Sentinel 或 Cluster，否则重启恢复只覆盖进程故障。
- nodeID 唯一靠人工约定，示例故意撞车展示代价；生产要用带机器标识与时间戳的复合 ID 或集中发号。
- 取模分片在片数变化时会大量迁移 key；生产用一致性哈希或预设逻辑片数。
- 未验证跨地域 RTT 下的集中式延迟：当前四个 Redis 都在回环地址，缺异地机器与受控网络延迟条件。

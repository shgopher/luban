# 41.11 示例区：Redis Cluster 重定向、迁移与变慢排查

对应正文：[41.11 Redis 集群与变慢排查](../../../v2/L4-组件与技术/41-缓存/41.11-Redis集群与变慢排查.md)

全部实验在一台 macOS（Apple Silicon）+ Docker Desktop 29.9.2 上跑，Redis 镜像钉死
`redis:7.4-alpine`。容器内是回环网络，绝对延迟会比线上漂亮，**量级与因果关系一致**。
`raw/` 下是原始回显，正文里的数字都能在里面找到。

## 起环境

```bash
./real-tests.sh up      # 建网络 cn41（172.31.0.0/24）+ 3 主 3 从 + 一台单机实例 172.31.0.20
```

节点：`172.31.0.10/11/12` 三个主（槽区间 0–5460 / 5461–10922 / 10923–16383），
`172.31.0.13/14/15` 是它们的从；`--cluster-node-timeout 5000`（默认 15000，这里调小是为了让状态收敛快）。

## 跑正文里的四组实验

```bash
./real-tests.sh facts     # 槽号、MOVED、CROSSSLOT、COUNTKEYSINSLOT        → raw/raw-facts.txt
./real-tests.sh client    # 裸客户端的四种行为（MOVED / ASK / 打转）        → raw/raw-client.txt
./real-tests.sh load      # go-redis 集群客户端基线压测                     → raw/raw-goredis-baseline.txt
./real-tests.sh migrate   # 带负载迁移含 19MB 大 hash 的槽                  → raw/raw-migrate.txt
./real-tests.sh slowlog   # 两端慢日志里的 MIGRATE / RESTORE-ASKING         → raw/raw-slowlog-migrate.txt
```

变慢排查那半篇在单机实例上做：

```bash
./slow-tests.sh bigkey      # HGETALL / HSCAN / DEL / UNLINK               → raw/raw-slow-bigkey.txt
./slow-tests.sh intrinsic   # 固有延迟基线，含限 CPU 0.2 核的对比          → raw/raw-slow-intrinsic.txt
./slow-tests.sh memory      # 碎片（灌删过 / 全新实例）+ fork             → raw/raw-slow-memory.txt
./slow-tests.sh aof         # 无 AOF / everysec / always 的延迟分布        → raw/raw-slow-aof.txt
./slow-tests.sh buffers     # 输出缓冲默认值 + 真实 client list 行         → raw/raw-slow-buffers.txt
```

原理版不需要任何组件（连 Docker 都不用）：

```bash
go run ./principle          # 三种客户端在同一段迁移过程里的对比 → raw/raw-principle.txt
go run ./principle/minimal  # 约 50 行的最小版：值="v1"，共 3 次请求
```

## 代码结构

| 路径 | 作用 |
|---|---|
| `principle/main.go` | 假集群 + 三种客户端（159 行），打印每一跳 |
| `principle/minimal/main.go` | 只保留槽表与两种重定向的最小实现 |
| `internal/slot/slot.go` | CRC16-XMODEM + 槽号 + Hash Tag 解析 |
| `cmd/raw/main.go` | 手写 RESP 客户端：`-ask` / `-follow` / `-newconn` 三个开关演示四种行为 |
| `cmd/goredis/main.go` | go-redis 集群客户端压测（p50/p99/max） |
| `cmd/migrate/main.go` | 手工迁槽五步 + 大 key 迁移耗时 |
| `cmd/slow/main.go` | 大 hash 的四种读删方式计时 + 慢日志回显 |
| `cmd/probe/main.go` | 单实例延迟分布（用来对比 AOF 三档） |
| `real-tests.sh` / `slow-tests.sh` | 上面所有实验的入口，原始输出落 `raw/` |

交叉编译进容器跑（宿主机连不到容器内网，集群心跳里是容器 IP）：

```bash
GOOS=linux GOARCH=arm64 go build -o bin/c411-raw ./cmd/raw     # 其余 cmd/* 同理
docker run --rm --net cn41 -v "$PWD":/w -w /w alpine:3.20 /w/bin/c411-raw -key=foo
```

## 会漂的数字

复跑时下面这些会变，量级不会变：

- **`MIGRATE` 单批耗时**：大 key 那批在本机是 193–288ms（文中取 237.236ms 那一次），随宿主机负载浮动；小 key 批次 0.6–3ms。
- **`HGETALL` 客户端耗时**：24–48ms；服务端慢日志 8–20ms（差值是 3MB 左右的传输与解析）。
- **`DEL` 十万 field**：5.8–35ms（首次测量偏高，之后稳定在 6ms 上下），`UNLINK` 66–341µs。
- **`--intrinsic-latency` 的最坏值**：同一台机器空闲时 133µs 到 6.5ms 都见过，取决于宿主机上其他容器；限 CPU 0.2 核时 320–524µs。**只能同一时段结对比较，不能跨时段比。**
- **总线流量**：11KB/s 上下（6 节点、超时 5s），随节点数线性增长的主要是 gossip 段。
- **AOF 三档**：`always` 的 P50 815µs、吞吐 14080；`everysec` 与不开 AOF 基本无差别（103µs / 108µs）。

## 踩过的坑

- `--cluster-announce-ip` 必须写容器 IP。写 `127.0.0.1` 会让心跳指向容器自己的回环，gossip 永远合不成一个集群。
- 建完立刻查 `cluster info` 可能看到 `cluster_state:fail`，等 2–3 秒；判据是 `cluster_slots_assigned:16384`。
- `ASKING` 是**连接级**的一次性标记。每条命令新建连接的客户端，即使实现了 `ASKING` 也会打转（`-newconn` 就是复现这个坑的开关）。
- `COUNTKEYSINSLOT` 是节点本地的账，在非属主节点上恒为 0。
- 迁移大 key 时源节点和目标节点各卡一次：源 `MIGRATE`、目标 `RESTORE-ASKING`，两条都会进慢日志。

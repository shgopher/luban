# 48.6 产品（etcd / Consul / ZooKeeper / Nacos）· 示例包

对应正文：[48.6 产品：etcd / Consul / ZooKeeper / Nacos](../../../v2/L4-组件与技术/48-配置与协调/48.6-产品.md)

五个子目录，都要真跑：

| 目录 | 是什么 | 依赖 | 一句话 |
|---|---|---|---|
| `principle/` | 原理版：副本落后 d 毫秒时，一次随机读有多大概率读到旧值 | 只要 Go | 把「会不会旧」算成一个数 |
| `etcd/` | 生产版（一）：真实 etcd 3.5.17 三节点的读口径、断线续传、租约失效 | Docker + etcd 3.5.17 | 本地读给你旧世界且不报错 |
| `consul/` | 生产版（二）：真实 Consul 1.20 三节点的读口径、blocking query、TTL 摘除 | Docker + Consul 1.20 | 没有推送，摘除比检测慢 7 倍 |
| `zk/` | 生产版（三）：真实 ZooKeeper 3.9.3 三节点的一次性 watch、会话超时 | Docker + ZooKeeper 3.9.3 | 通知一次就作废 |
| `nacos/` | 生产版（四）：真实 Nacos 2.4.3 单机的临时/持久实例、配置长轮询 | Docker + Nacos 2.4.3 | 连接一断，100 毫秒就摘 |

## 1. 原理版

```bash
cd principle
go run .
```

固定种子（`rand.NewSource(42)`），20 万次读，输出可复现：

```text
    副本落后      本地读陈旧率   1-e^(-λd)      多数派读  每次读多花的代价
---------------------------------------------------------------------------------
   0.2ms       1.96%       1.98%    0.00%  ≈1 个 RTT（同机 <1ms）
   1.0ms       9.55%       9.52%    0.00%  ≈1 个 RTT（同 AZ 1–5ms）
   5.0ms      39.42%      39.35%    0.00%  ≈1 个 RTT（同 AZ 1–5ms）
  50.0ms      99.35%      99.33%    0.00%  ≈1 个 RTT（跨城 10–30ms）
```

它是**模型**，不是任何产品的性能：假设写按泊松过程到达、副本恒定落后 d。用来算窗口大小，不证明产品行为。

## 2. etcd 生产版

### 起三节点集群

```bash
docker network create luban486

for i in 1 2 3; do
  port=$((2378 + i * 100))
  docker run -d --name etcd486-$i --network luban486 -p $port:2379 \
    quay.io/coreos/etcd:v3.5.17 etcd \
    --name n$i --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 \
    --advertise-client-urls http://etcd486-$i:2379 \
    --listen-peer-urls http://0.0.0.0:2380 \
    --initial-advertise-peer-urls http://etcd486-$i:2380 \
    --initial-cluster 'n1=http://etcd486-1:2380,n2=http://etcd486-2:2380,n3=http://etcd486-3:2380' \
    --initial-cluster-token luban486 --initial-cluster-state new
done
```

客户端端口：2478 / 2578 / 2678。

### 跑

```bash
cd etcd
go run . -scenario=stale -reads=300 -read-from=http://127.0.0.1:2678   # 读口径：serializable vs linearizable
go run . -scenario=watch                                             # 断线续传 + compaction 后的 ErrCompacted
go run . -scenario=lease -ttl=5                                      # 停止续约后多久消失
```

「副本落后」那组输出要先制造分区：切断 leader 到某台 follower 的 peer 复制（只掐 2380，不动客户端端口 2379）。

```bash
# 先确认 leader 是哪个：看 IS LEADER 列
docker exec etcd486-1 etcdctl --endpoints=http://127.0.0.1:2379 endpoint status --cluster -w table

# 假设 leader 是 etcd486-1、目标 follower 是 172.18.0.4，在 leader 的 netns 里丢包
docker run --rm --network container:etcd486-1 --cap-add NET_ADMIN alpine:latest \
  sh -c 'apk add -q iptables; iptables -A OUTPUT -d 172.18.0.4 -p tcp --dport 2380 -j DROP'

go run . -scenario=stale -reads=300 -read-from=http://127.0.0.1:2678
```

去掉规则最快的办法是重启 leader 容器（netns 重建，iptables 规则随之消失）：`docker restart etcd486-1`。

### 原始输出

`raw/raw-stale-healthy.txt`、`raw/raw-stale-partitioned.txt`、`raw/raw-watch.txt`、`raw/raw-lease.txt`。

**会漂的数**：`revision` 每次运行都不同（全局递增），`lease ID` 随机，毫秒时间戳 ±200ms。正文引用的是相对关系（「比上次大」「落后 316051 条」），不是具体值。

## 3. Consul 生产版

```bash
for i in 1 2 3; do
  port=$((8500 + (i-1)*100))
  docker run -d --name consul486-$i --network luban486 -p $port:8500 \
    hashicorp/consul:1.20 agent -server -ui=false -bootstrap-expect=3 \
    -node=consul486-$i -bind=0.0.0.0 -client=0.0.0.0 \
    -datacenter=dc1 -retry-join=consul486-1
done
```

选主要等 5–10 秒，`curl localhost:8500/v1/status/leader` 返回非空才算好。

```bash
cd consul
go run . -scenario=stale -reads=300    # 默认读 vs ?consistent
go run . -scenario=blocking           # 变更 1.025s 到达；没变更挂满 wait
go run . -scenario=ttl                # critical 10s；摘除 1m13s（要等 80 秒左右）
```

`-scenario=ttl` 用的是 `DeregisterCriticalServiceAfter=1m`：Consul 对它有最小值限制，写 `15s` 不会按 15 秒执行。

原始输出：`raw/raw-ttl.txt`。

**会漂的数**：`X-Consul-Index` 每次不同；`ttl` 场景的摘除时间在 1m10s–1m20s 之间浮动（anti-entropy 周期决定）。

## 4. ZooKeeper 生产版

```bash
for i in 1 2 3; do
  port=$((2180 + i))
  docker run -d --name zk486-$i --network luban486 -p $port:2181 \
    -e ZOO_MY_ID=$i \
    -e "ZOO_SERVERS=server.1=zk486-1:2888:3888;2181 server.2=zk486-2:2888:3888;2181 server.3=zk486-3:2888:3888;2181" \
    -e ZOO_4LW_COMMANDS_WHITELIST='*' \
    -e ZOO_TICK_TIME=2000 -e ZOO_INIT_LIMIT=10 -e ZOO_SYNC_LIMIT=5 \
    zookeeper:3.9.3
done
echo srvr | nc -w2 localhost 2182 | grep Mode   # 看谁是 leader
```

```bash
cd zk
go run . -scenario=watch              # 一次性 watch：第 2 次变更收不到
go build -o /tmp/zk486 . && /tmp/zk486 -scenario=session && /tmp/zk486 -scenario=poll
```

`session` 与 `poll` 要**用同一个二进制连续跑两条**：第一条创建临时节点后立即退出（不 Close 会话），第二条从另一个会话观察它什么时候消失。中间不要重新 `go run`，否则编译耗时会被算进去。

**会漂的数**：消失时间在 5.5s–6.2s 之间（会话超时 5s + 服务端清理）；节点路径里的父节点要先建好，否则 `Create` 报 `node does not exist`（代码里已处理）。

**已知缺口**：ZK 3.6+ 的持久 watch（`addWatch -m persistent`）在 go-zookeeper v1.0.4 里没有封装，本示例没能在 Go 里验证这一条，正文已标注。

## 5. Nacos 生产版

```bash
docker run -d --name nacos486 --network luban486 \
  -e MODE=standalone -e NACOS_AUTH_ENABLE=false \
  -p 8848:8848 -p 9848:9848 -p 9849:9849 \
  nacos/nacos-server:v2.4.3
```

就绪判断：`curl -s localhost:8848/nacos/v1/console/health/readiness` 返回 `{"status":"UP"}`（冷启动约 40–60 秒）。

```bash
cd nacos
go build -o /tmp/nacos486 .
/tmp/nacos486 -scenario=instance   # 注册临时 + 持久实例后立即退出
/tmp/nacos486 -scenario=poll       # 观察：临时实例 ~100ms 消失，持久实例留下
/tmp/nacos486 -scenario=config     # 配置长轮询：3.41s / 88ms 两次
```

**缺什么条件**：单机没有副本，所以「跨节点读到旧实例列表」这条没测；要验证它需要三节点 + 外置 MySQL（Nacos 集群模式下配置数据必须外置）。正文已标注这一格未验证。

## 清理

```bash
docker rm -f etcd486-1 etcd486-2 etcd486-3 \
             consul486-1 consul486-2 consul486-3 \
             zk486-1 zk486-2 zk486-3 nacos486
docker network rm luban486
```

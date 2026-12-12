# 41.6 生产版：Redis Cluster 热点 key 与分片实测

对应节：[41.6 热点 key 与分片](../../../v2/L4-组件与技术/41-缓存/41.6-热点key与分片.md)

这一版把「热点 key」放进真实 Redis Cluster 里跑：3 主 3 从、16384 槽，
围绕同一个热点商品 key `product:42` 做六个实验——单 key 必落单槽（MOVED）、
后缀打散、Hash Tag 反面教材、写扇出/读聚合放大、主写→从可见的复制延迟、副本 READONLY。

## 前置

| 组件 | 版本 | 说明 |
|---|---|---|
| Docker | 29.9.2（Docker Desktop） | 需要能创建 bridge 网络 |
| Redis | 7.4-alpine（镜像本地已有） | 6 个节点，容器内端口统一 7000 |
| Go | 1.27 | 交叉编译静态二进制，进容器跑（宿主机连不到容器内网） |

## 起集群

```bash
docker network create --subnet 172.30.0.0/24 hotkeynet
for i in 0 1 2 3 4 5; do
  ip=172.30.0.1$i; port=$((7100+i))
  docker run -d --rm --name rc$port --net hotkeynet --ip $ip redis:7.4-alpine \
    redis-server --port 7000 --cluster-enabled yes --cluster-config-file nodes.conf \
    --cluster-node-timeout 5000 --appendonly no --cluster-announce-ip $ip
done
# 建集群（3 主 3 从，--cluster-yes 免交互）
docker run --rm --net hotkeynet redis:7.4-alpine \
  redis-cli --cluster create 172.30.0.10:7000 172.30.0.11:7000 172.30.0.12:7000 \
  172.30.0.13:7000 172.30.0.14:7000 172.30.0.15:7000 --cluster-replicas 1 --cluster-yes
```

> 宿主机（macOS）连不到 172.30.0.x，所以建集群和跑程序都要在网络内的容器里做。
> 节点名 rc7100..rc7105 只是容器名，IP 才是集群身份。

## 跑法

```bash
cd tools/examples/41.6-redis-hotkey
go vet . && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o hot416-linux .
docker run --rm --net hotkeynet -v "$PWD":/data -w /data redis:7.4-alpine ./hot416-linux -scenario=all
# 也可单跑：-scenario=slot|spread|sametag|fanout|lag|readonly
```

## 真实输出（macOS + Apple M1，Docker 29.9.2，Redis 7.4，2026-12-12 实测，见 raw-cluster.txt）

```
== slot ==
key "product:42" → 槽 12456 → 主节点 172.30.0.12:7000
直连 172.30.0.10 写它（集群客户端会自动跟进，裸客户端不会）→ MOVED 12456 172.30.0.12:7000

== spread ==（节选，16 行逐 key 的槽号见 raw-cluster.txt）
  product:42:r0   槽 2942  → 172.30.0.10:7000
  product:42:r1   槽 7007  → 172.30.0.11:7000
  ...
分布汇总：
  172.30.0.10:7000 ← 5 个分片
  172.30.0.11:7000 ← 6 个分片
  172.30.0.12:7000 ← 5 个分片

== sametag ==
写法 {product:42}:r%d  ：16 个 key 落了 1 个槽 → 槽 12456（主节点 172.30.0.12:7000）
写法 product:{42}:r%d  ：16 个 key 落了 1 个槽 → 槽 8000（主节点 172.30.0.11:7000）

== fanout ==
写：单 key 90.44µs/次；写 16 个分片 205.818µs/次 → 写放大 2.3 倍
读：单 key 53.043µs/次；聚合 16 个分片 135.329µs/次 → 读放大 2.6 倍

== lag ==
product:42 在 172.30.0.12:7000，它的副本是 172.30.0.13:7000
主写 → 从可见，10 轮：min 132.125µs / avg 185.649µs / max 251.375µs（含 100µs 轮询粒度）

== readonly ==
副本直读（未开 READONLY）→ value="" err=MOVED 12456 172.30.0.12:7000
READONLY 后副本直读 → value="v1797057656661788833" err=<nil>
```

## 数字会怎么漂

- `spread` 的槽号与三台机器的分片比例随 CRC16 结果浮动（16 个 key 落哪台都是大概率均匀），但「1 个槽」和「全落在 172.30.0.x 的 3 台主节点上」不变。
- `fanout` 的绝对耗时随机器漂；**倍数**的意义在于：即使用 pipeline 把 16 条命令压进 1 个来回，本机也有 2–3 倍放大，跨网络（每分片独立网络包）时更高。
- `lag` 是同机回环的下界（百微秒级）；生产环境跨机房通常是毫秒到几十毫秒。轮询间隔 100µs 计入了测得值。
- `slot` 的槽号 12456 对 `product:42` 是恒定的（CRC16 只跟 key 字符串有关），换任何集群都一样。

## 环境坑

- 宿主机端口 7000 被 macOS AirPlay（ControlCenter）占用——所以容器内统一用 7000，靠 IP 区分节点，不在宿主机上映射端口。
- 不要用 `--cluster-announce-ip 127.0.0.1` + bridge 网络：容器间的集群总线（bus port）握手会永远等不到（gossip 目标是彼此的 loopback），`Waiting for the cluster to join` 卡死。
- 每个容器内端口都是 7000，`docker exec rc7102 redis-cli -p 7000 ...`，别 exec 到容器里还连 7102。

## 清理

```bash
for i in 0 1 2 3 4 5; do docker rm -f rc$((7100+i)); done
docker network rm hotkeynet
```

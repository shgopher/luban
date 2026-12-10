# 48.4 Leader 选举 · 示例包

对应正文：[48.4 Leader 选举](../../../v2/L4-组件与技术/48-配置与协调/48.4-Leader选举.md)

三个子目录，都要真跑：

| 目录 | 是什么 | 依赖 | 一句话 |
|---|---|---|---|
| `principle/` | 原理版：TTL 与双主窗口的蒙特卡洛 | 只要 Go | 算清「TTL 调大调小都躲不开双主」 |
| `etcd/` | 生产版（一）：真实 etcd 三节点的竞选、暂停、fencing、quorum 丢失 | Docker + etcd 3.5.17 | 把「旧主暂停后仍在写」演出来 |
| `mysql/` | 生产版（二）：真实 MySQL 8.0.46 的租约与 term 单调、时钟陷阱 | Docker + MySQL 8.0 | 租约和业务数据同库时，term 怎么落地 |

## 1. 原理版

```bash
cd principle
go run .
```

固定种子（`rand.NewSource(42)`），输出可复现：

```text
TTL(s)  触发选举       选举P50        选举P99        选举后双主写
3       0.94%      3.15s        3.28s        97.81%
5       0.87%      5.15s        5.28s        97.76%
```

200000 次试验，几秒跑完。它是**模型**，不是真实系统：暂停分布、检测延迟都是假设，用来算窗口大小，不证明任何产品行为。

## 2. etcd 生产版

### 起三节点集群

```bash
docker network create luban484

for i in 1 2 3; do
  port=$((2378 + i * 100))
  docker run -d --name etcd484-$i --network luban484 -p $port:2379 \
    quay.io/coreos/etcd:v3.5.17 etcd \
    --name n$i --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 \
    --advertise-client-urls http://etcd484-$i:2379 \
    --listen-peer-urls http://0.0.0.0:2380 \
    --initial-advertise-peer-urls http://etcd484-$i:2380 \
    --initial-cluster 'n1=http://etcd484-1:2380,n2=http://etcd484-2:2380,n3=http://etcd484-3:2380' \
    --initial-cluster-token luban484 --initial-cluster-state new
done
```

客户端端口：2379 / 2479 / 2579。

### 跑

```bash
cd etcd
go run . -scenario=election     # 官方 concurrency.Election：竞选 / Resign / 队列接任
go run . -scenario=pause -fence=false   # 暂停 8s，无 fencing → 旧主覆盖新主
go run . -scenario=pause -fence=true    # 同一暂停，有 fencing → 旧主写被拒
go run . -scenario=quorum       # 另开一个终端，4s 后 docker stop etcd484-2 etcd484-3
```

`-pause-after/-pause-len` 可调暂停时机与长度；`-scenario=quorum` 需要外部停节点，程序最多等 40s。

### 原始输出

`raw-election.txt`、`raw-pause-nofence.txt`、`raw-pause-fence.txt`、`raw-quorum.txt`。

**会漂的数**：`revision` 每次运行都不同（全局递增），`session lease ID` 也是随机的。正文引用的是相对时间与「大小关系」，不是具体 revision。

## 3. MySQL 生产版

```bash
docker run -d --name mysql484 -e MYSQL_ALLOW_EMPTY_PASSWORD=yes \
  -e MYSQL_DATABASE=luban484 -p 3406:3306 mysql:8.0
mysql -h127.0.0.1 -P3406 -uroot -e "SET GLOBAL time_zone='+08:00'"
```

`+08:00` 不是随便设的：正文的时钟陷阱要靠它复现（数据库 +08:00，应用 UTC）。

```bash
cd mysql
go run . -scenario=lease            # A 抢主 → A 暂停 → B 接管 → A 旧 term 被拒
go run . -scenario=lease -fence=false  # 对照：去掉 fencing 条件，旧主覆盖
go run . -scenario=clock            # 应用 UTC 写租约，数据库看已经过期 8 小时
```

原始输出：`raw-lease-fence.txt`、`raw-lease-nofence.txt`、`raw-clock.txt`。

**会漂的数**：每次的时间戳与毫秒相对值（`[ 7218ms]` 附近 ±300ms），`TIMESTAMPDIFF` 的 `-28795s` 会随执行时刻变。判据是符号与量级，不是个位数。

## 清理

```bash
docker rm -f etcd484-1 etcd484-2 etcd484-3 mysql484
docker network rm luban484
```

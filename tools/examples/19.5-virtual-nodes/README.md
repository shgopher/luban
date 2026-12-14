# 19.5 虚拟节点 · 示例区

对应正文：[19.5 虚拟节点](../../../v2/L1-分布式原理/19-数据分区/19.5-虚拟节点.md)。

本目录两个演示对应正文的「原理版」和「生产版」：

- `main.go` / `weak.go` —— 原理版：纯 Go，无外部依赖，跑出 v 从 1 到 1000 的负载方差与迁移比例，以及弱哈希的聚簇效应。
- `prod/` —— 生产版：Redis Cluster 7.4.1 的真实扩容、迁移、故障与自愈回显。

## 一、原理版

前置：Go 1.21+（本机实测 go1.27.1 darwin/arm64）；无需外部依赖。

```bash
cd tools/examples/19.5-virtual-nodes
go run main.go
go run weak.go
```

真实回显（`raw.txt`，2026-12-14，本机 go1.27.1）：

```
每节点token  最大/平均        变异系数         扩容 3→4 迁移
1         1.98         0.75         29.4%
10        1.26         0.21         23.6%
100       1.09         0.08         24.8%
1000      1.03         0.02         24.8%

弱哈希(无finalizer) 3节点×10vnode: 7% / 4% / 89%
原始计数: 700/400/8900
```

要点：

- 最大/平均从 1.98 降到 1.03、变异系数从 0.75 降到 0.02：这是虚拟节点「降方差」的收益；
- 迁移比例始终约 25%：这是「新增节点份额 1/(N+1)」，与 v 无关；
- `weak.go` 去掉 splitmix64 finalizer 后，3 节点 ×10 vnode 退化成 7%/4%/89%——token 字符串只差后缀、FNV-1a 雪崩不足导致聚簇。

浮动说明：哈希函数、输入字符串与随机种子都钉死，四行输出在任意 Go 版本上可复现（整数溢出行为由 Go 规范固定）。改 `keys`、`trials` 或 `node-%d#%d` 命名会改变数字，属预期。弱哈希那组数字对哈希实现极其敏感，换哈希函数结果会完全不同，这正是正文「上线前先查分布」的理由。

## 二、生产版 prod/

前置：一台能跑 Docker 的 Linux 主机（本次实测 Ubuntu 22.04 / Docker 29.10.2），用 `redis:7.4.1` 官方镜像，起 4 个节点（7000–7003，其中 7003 为后来扩容加入）。

注意：正文讲虚拟节点，Redis Cluster 用的是**固定 16384 槽**（可理解为「槽位数固定、每个节点管一段槽」的预分片），并非动态 token 环。这里用它做生产版，是因为它把「降迁移、均匀分槽、节点故障自愈」这几件事在真实集群里跑了出来，便于和虚拟节点对照：两者都把「物理节点」与「数据落点」解耦，区别在槽/token 是固定还是动态。正文「虚拟节点 vs 固定槽位」一节专门讲这个差别。

### 2.1 三主集群 + 槽位分配

```bash
docker network create luban195-net
for p in 7000 7001 7002; do
  docker run -d --name luban195-redis-$p --network luban195-net -p $p:$p redis:7.4.1 \
    redis-server --port $p --cluster-enabled yes --cluster-config-file nodes.conf \
    --cluster-node-timeout 5000 --appendonly yes
done
docker exec luban195-redis-7000 redis-cli -p 7000 --cluster create \
  luban195-redis-7000:7000 luban195-redis-7001:7001 luban195-redis-7002:7002 \
  --cluster-replicas 0 --cluster-yes
```

真实回显（`prod/raw-prod.txt`）：三主各 5461/5462/5461 槽，`All 16384 slots covered`。

### 2.2 灌 3000 个 key，看落点

```bash
seq 0 2999 | awk '{printf "SET user:%d v%d\n", $1, $1}' > /tmp/set.txt
docker exec -i luban195-redis-7000 redis-cli -c -p 7000 < /tmp/set.txt > /dev/null
for p in 7000 7001 7002; do docker exec luban195-redis-$p redis-cli -p $p dbsize; done
```

真实回显：1001 / 1000 / 1000，三个节点几乎均分。

### 2.3 扩容到 4 主：迁移比例

```bash
docker run -d --name luban195-redis-7003 --network luban195-net -p 7003:7003 redis:7.4.1 \
  redis-server --port 7003 --cluster-enabled yes --cluster-config-file nodes.conf \
  --cluster-node-timeout 5000 --appendonly yes
docker exec luban195-redis-7000 redis-cli -p 7000 --cluster add-node \
  luban195-redis-7003:7003 luban195-redis-7000:7000
NEWID=$(docker exec luban195-redis-7003 redis-cli -p 7003 cluster myid)
docker exec luban195-redis-7000 redis-cli -p 7000 --cluster reshard luban195-redis-7003:7003 \
  --cluster-from all --cluster-to $NEWID --cluster-slots 4096 --cluster-yes
for p in 7000 7001 7002 7003; do docker exec luban195-redis-$p redis-cli -p $p dbsize; done
```

真实回显：748 / 754 / 751 / 747，新节点接过 747/3000 = 24.9%，与理论 `1/(N+1)=25%` 吻合。

### 2.4 两条失败路径

```bash
# A. CROSSSLOT：一条命令操作不同槽的 key
docker exec -i luban195-redis-7000 redis-cli -c -p 7000 MSET user:0 a user:1 b
# CROSSSLOT Keys in request don't hash to the same slot

# B. MOVED：客户端不用 -c，连错节点
docker exec -i luban195-redis-7000 redis-cli -p 7000 GET user:1234
# MOVED 15814 172.27.0.4:7002
docker exec -i luban195-redis-7000 redis-cli -c -p 7000 GET user:1234
# v0
```

### 2.5 故障与可退

```bash
docker stop luban195-redis-7002
docker exec luban195-redis-7000 redis-cli -p 7000 cluster info | grep cluster_state
# cluster_state:fail，cluster_slots_fail:4096
docker exec -i luban195-redis-7000 redis-cli -c -p 7000 GET user:0
# CLUSTERDOWN The cluster is down

docker start luban195-redis-7002   # 可退：重启故障节点
docker exec luban195-redis-7000 redis-cli -p 7000 cluster info | grep cluster_state
# cluster_state:ok，cluster_slots_fail:0
docker exec -i luban195-redis-7000 redis-cli -c -p 7000 GET user:0
# v0
```

浮动说明：Redis 的 key→槽映射由 CRC16 固定，同一批 key 的落点可复现；reshard 时哪些槽被搬走由 `--cluster-from all` 的分配决定，换一批 key 或换槽数，具体 dbsize 会变，但「新节点份额约 1/(N+1)」这个结论不变。容器 IP（172.27.0.x）由 Docker 分配，换了网络会变，属预期。原始回显在 `prod/raw-prod.txt`。

### 2.6 清理

实验容器 `luban195-redis-7000` 至 `7003` 保留在远程主机，供复核；需要停掉时用 `docker stop`，需要彻底移除时由使用者自行确认后执行 `docker rm`。本示例区不含任何删除动作。

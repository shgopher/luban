# 17.3-partition-tradeoff：分区期间的取舍

[17.3-分区期间的取舍](../../../v2/L1-分布式原理/17-CAP与PACELC/17.3-分区期间的取舍.md) 的配套代码：原理版用纯 Go 把同一批少数派写在三种策略下的账算清；生产版用 etcd 3.5.16 三节点与 Redis 7.4.1 主从做真实断网对照。

## 原理版：6000 条写的三本账

```bash
cd principle
GO111MODULE=off go run main.go
```

输入固定：30 秒 × 200 QPS = 6000 条少数派写；其中 600 条落在 200 个热点 key（每 key 3 条并发）；有界队列上限 500。完整回显见 `principle/raw-local.txt` 与 `principle/raw-remote.txt`，本机 Go 1.27.1/darwin 与远程 Go 1.24.5/linux 逐字一致：

```text
CP：接受 0，拒绝 6000
AP：接受 6000，冷 key 保留 5400，热 key 200 个各 3 写 LWW 保留 200，静默丢 400，最终保留 5600
降级：队列上限 500，入队 500，溢出丢弃 5500
```

前六行是独立故障下的可用率账：p=0.99、n=3、q=2 时 CP 为 0.999702、AP 为 0.999999，差 0.0297 个百分点。它说明独立故障不是 CP 的痛点，相关故障才是。

## 生产版：etcd 拒写 vs Redis 照写

```bash
bash prod/run.sh
```

前置：Docker；镜像 `quay.io/coreos/etcd:v3.5.16` 与 `redis:7.4.1`。脚本只创建 `luban173-net` 和 `luban173b-*` 容器、改动演示 key 与 `replica-read-only`，不执行 `docker rm` / `docker network rm`；重复运行会复位演示 key。若 `172.38.73.0/24` 与已有网络冲突，先改脚本里的 `NET` 与 `IP1..IPR` 再跑。

真实回显：`prod/raw-prod-remote.txt`（远程 Docker 29.10.2 / Linux），包含两侧写入、断网后的 etcd `context deadline exceeded` 与 Redis 分叉、恢复后 etcd 追平到 `PAID-beijing`、Redis 从库静默回到 `beijing:apple`，以及把从库改回只读后得到 `READONLY` 的可退路径。

⚠️ Redis 从库默认只读；这里显式设为 `replica-read-only no` 才让它接受少数派写，这是演示“照写”风险的开关，不是推荐的生产配置。远程实验只新建容器、网络与 `/tmp/luban173-verify/` 目录，未删除任何已有内容；口令未使用、未落盘，走公钥登录。

# 7.5 调度与亲和性 · 示例区

对应节：[7.5 调度与亲和性](../../../v2/L0-运行时底座/7-容器编排/7.5-调度与亲和性.md)。

本目录有两层演示，均可独立重跑：

## 原理版（principle/main.go）

一个 100 行的教学版调度器，固定输入、无随机数，把「过滤 + 打分」写成六笔可手算的账：

- 账1：`requests=8000m` 在 4C 节点放不下，`limits` 不参与过滤；
- 账2：A(50%/50%) 与 B(90%/10%) 平均空闲率都是 50%，Balanced 公式分出胜负；
- 账3：required anti-affinity + 5 副本 / 3 节点 → 2 Pending；
- 账4：topologySpread maxSkew=1，4 副本 / 3 AZ → 2:1:1；
- 账5：NoSchedule 挡新 Pod，容忍后放行；NoExecute 未预置；
- 账6：抢占只写 `nominatedNodeName`，下个周期才绑定。

跑法（本机或任意装 Go 的机器）：

```bash
cd principle && go run main.go
go vet main.go
```

真实回显：`raw/principle-local.txt`（本机 Go 1.27.1 / darwin）与远程 Ubuntu 24.04.1 / Go 1.24.5 / linux 逐字一致，sha1 `10c3c46212622797048ffe55c47b7838e3f4a2bb`。

## 生产版（production/run.sh）

远程 Ubuntu 24.04.1 + kind v0.26.0 + kindest/node v1.32.0 + kubectl v1.31.0，3 节点集群 `d75`（control-plane / worker / worker2，分别打 az-a / az-b / az-c 与 workload 标签）。

前置：远程已装 Docker、Go、kind、kubectl；`kindest/node:v1.32.0` 镜像可用。集群名固定 `d75`，脚本只在该集群里创建/删除对象。

跑法（在远程执行）：

```bash
cd /root/luban75-verify-20261215
./bin/kind create cluster --config kind75.yaml --wait 240s
./bin/kubectl wait --for=condition=Ready node --all --timeout=180s
bash run.sh
```

真实回显：`raw/production-remote.txt`（461 行）。关键账：

- 账1：同样 `limits=8`，`requests=8` 的 Pod Pending、`requests=10m` 的 Running——过滤只看 requests；
- 账3：required anti-affinity 5 副本 / 3 节点 → 3 Running + 2 Pending，事件 `0/3 nodes are available: 3 node(s) didn't match pod anti-affinity rules`；改 preferred 后 5 个全 Running；
- 账4：topologySpread maxSkew=1，4 副本 / 3 AZ → 某一个 AZ 两个、另两个各一个（2:1:1），本轮是 az-b 两个，对照节点 AZ 标签可复核；
- 账5：NoSchedule 下无容忍 Pod Pending、有容忍 Pod Running；打 NoExecute 后该 Pod 进入 `Terminating`；两条污点都去掉后回滚；
- 账6：真抢占——牺牲者 `victim` 先占 d75-worker 的 800m，`preemptor`（1000000）到来后 t1/t2 轮询到 `NODE=<none> NOMINATED=d75-worker`（占位中间态），t3 起 `NODE=d75-worker NOMINATED=<none>`（真正绑定），`victim` 被标准 DELETE 删除；
- 失败路径：不存在的节点标签 → 永久 Pending，事件 `0/3 nodes are available: 3 node(s) didn't match Pod's node affinity/selector`。

浮动说明：Pod 名后缀、IP、AGE 会随环境漂移；账3/账4 的具体节点分布由调度器决定，但副本数与 Pending 数稳定。账6 的 `nominatedNodeName` 中间态窗口很短（约 1 秒内），高频轮询才抓得到。

清理：脚本末尾删除自己创建的 Deployment / Pod / PriorityClass；集群 `d75` 保留供复核，复核后用 `./bin/kind delete cluster --name d75` 单独删除。远程只建 `/root/luban75-verify-20261215/`，未删远程既有任何对象。

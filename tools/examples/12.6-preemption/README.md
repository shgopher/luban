# 12.6 抢占、优先级与排队：可复跑证据

对应节：[12.6 抢占、优先级与排队](../../v2/L0-运行时底座/12-集群资源调度/12.6-抢占-优先级与排队.md)。

## 原理版：8 槽位等待搬家

```bash
cd principle && go run . | tee ../raw/local-principle.txt
```

输入写死在源码里：8 个槽位、200 个时间片、高优在 `t%25 != 24` 的 192 拍到达、低优任务需要连续 10 拍。输出只有整数，不受机器性能影响。

- 不抢占：`high_served=0/192 high_wait=192 preempted=0 low_done=160 discarded_ticks=0`
- 抢占：`high_served=192/192 high_wait=0 preempted=192 low_done=7 discarded_ticks=1486`

本机 Go 1.27.1 / darwin arm64 与远程 189.24.91.75 的 Go 1.24.5 / linux amd64 逐字一致；原始回显见 `raw/local-principle.txt` 与 `raw/remote-principle.txt`，两份 sha1 都是 `e61be85e88db785e5c13342542bb49d3a9464bac`。

## 生产版：真 Kubernetes 抢占

环境：Docker 29.9.2（macOS）、kind v0.24.0、Kubernetes v1.31.0 节点、kubectl v1.36.1。`kindest/node:v1.31.0` 与 `registry.k8s.io/pause:3.10` 必须在节点内可用；本实验直接使用 kind 节点自带的 pause 镜像，不依赖外网拉取业务镜像。

首次建集群（把 kubeconfig 写在工作区，避免动 `~/.kube/config`）：

```bash
export KUBECONFIG=/tmp/luban126-kubeconfig.yaml
kind create cluster --config prod/00-cluster.yaml --wait 180s
kind get kubeconfig --name luban126 > "$KUBECONFIG"
```

反复运行实验：

```bash
export KUBECONFIG=/tmp/luban126-kubeconfig.yaml
bash prod/run.sh > raw/production.txt 2>&1
```

脚本只操作自建的 `luban126` 命名空间：8 个低优副本各 request 1000m CPU，工作节点 allocatable cpu=8；高优副本同样 request 1000m，于是触发一次 `Preempted`；`queue-only` 优先级更高但 `preemptionPolicy: Never`，只能 Pending；`04-bad-priority.yaml` 让 API 直接报 int32 类型错；最后把高优缩容到 0 回退，`queue-only` 变为 Running，而低优替补仍 Pending——等待按照优先级重新排队。

`raw/production.txt` 是完整真实回显。Pod 名、UID 与事件的 AGE 每次会变，固定的是：节点 cpu=8、8 个低优占满、1 次抢占事件、queue-only 的 `preemption: not eligible due to preemptionPolicy=Never.`、坏配置 `exit=1`、回退后 `queue-only 1/1 Running`。

远程服务器 189.24.91.75 只有 1 vCPU / 1 GiB 内存，不足以稳定运行控制面，因此生产版未在远程复跑；远程只执行了原理版 Go 程序。它属于「未验证 + 缺什么条件」，不是跨机器通过的证据。

# 5.3 地域与可用区的可复跑证据

对应正文：[5.3 地域与可用区](../../../v2/L0-运行时底座/5-云计算基础/5.3-地域与可用区.md)。

本目录只放能在真实机器上跑出来的东西；正文里出现的每个数字都能在这里找到回显。

## 1. 原理版：四笔账（Go，纯标准库）

```bash
cd principle
go run main.go                 # 本机
# 远程 Ubuntu：go run main.go；静态二进制再放进 alpine:3.20 容器跑一遍
```

输入全部写死，输出与机器无关；本机 go1.27.1/darwin、远程 go1.24.5/linux、远程 `alpine:3.20` 容器三端逐字一致。

真实回显：

| 环境 | raw 文件 |
|---|---|
| 本机 go1.27.1 darwin/arm64 | `raw/local-go1.27.txt` |
| 远程 Ubuntu 24.04.1 / go1.24.5 原生 | `raw/remote-go1.24-native.txt` |
| 远程 Docker 29.10.2 / alpine:3.20 容器 | `raw/remote-docker-go1.24.txt` |

三份文件里的 9 行输出逐字一致（本机与容器两份文件 sha1 `8ad7d586…`，远程原生文件另含 `go version` 与 `BUILD_OK` 两行）；内容为：光纤维时下限 0.50/10.00/100.00 ms、两 AZ 独立 99.999900% vs 共享单主 99.8999%、三种副本布局存活/多数派、4 次跨 AZ 6.0 ms vs 20 次跨 AZ 30.0 ms。

## 2. 生产版：远程 Ubuntu + Docker + kind

验证优先级：先远程 Ubuntu，远程 Docker 优先；本地 Docker 只用于一次失败的兜底尝试（见 `raw/local-docker-netem.txt`，本机 apk 装 iproute2 失败，最终证据全部来自远程）。

### 2.1 跨故障域时延（远程 Docker + tc netem）

```bash
# 在远程 Ubuntu 上执行，脚本只创建自己的网络/容器，结束即删
bash production/docker-netem.sh
```

- 镜像 `alpine:3.20`，`--cap-add NET_ADMIN`，`tc qdisc ... netem delay 1.5ms`。
- 基线 ping20：min/avg/max = 0.060/0.131/0.938 ms。
- 注入后 ping20：min/avg/max = 1.586/48.265/576.118 ms。
- **只看 min**：1.586 ms 与注入的 1.5 ms 对齐；avg/max 被当时宿主 load 60+ 的调度抖动拉高，不能当成 AZ 的真实延迟。

回显：`raw/remote-docker-netem.txt`。脚本：`production/docker-netem.sh`。

### 2.2 放置策略（远程已有 kind v1.31.0 集群，kubectl 在 control-plane 容器内）

```bash
docker exec -i d78-control-plane kubectl apply -f - < production/k8s-spread.yaml
docker exec d78-control-plane kubectl get pods -n luban53 -o wide
docker exec -i d78-control-plane kubectl apply -f - < production/k8s-bad-skew.yaml   # 预期被 API 拒绝
docker exec -i d78-control-plane kubectl apply -f - < production/k8s-bad-key.yaml    # 预期全部 Pending
docker exec d78-control-plane kubectl delete ns luban53                              # 可退
```

- 成功：`topologyKey: kubernetes.io/hostname` + `maxSkew: 1` + `DoNotSchedule`，3 副本落在 2 个节点（1 + 2），全部 Running。
- 失败 1：`maxSkew: 0` 被 API 拒绝，`Invalid value: 0: must be greater than zero`。
- 失败 2：`topologyKey: luban53/az`（没有任何节点有这个标签），3 个 Pod 全 Pending，事件含 `didn't match pod topology spread constraints (missing required label)`。
- 可退：删除自建 namespace `luban53`，回查显示 ABSENT。

回显：`raw/k8s-spread-evidence.txt`、`raw/k8s-fail-maxskew.txt`、`raw/k8s-fail-topologykey.txt`、`raw/k8s-rollback.txt`、`raw/k8s-node-labels.txt`（节点标签与资源压力条件）。

## 3. 会漂的数字

- Pod 名字、IP、AGE、`tc qdisc` 的 seed：每次运行都不同，不是结论。
- netem 后的 avg/max：依赖宿主负载，正文只引用与注入值对齐的 min。
- 云厂商 RTT 区间、跨 AZ 单价、形态成本倍数：正文标为经验量级，需以实测与价目表为准，不由本目录生成。

## 4. 远程清理口径

只在远程创建 `/root/luban53-20261216/`、自建容器/网络、自建 namespace `luban53`；没有删除任何远程既有容器、镜像、目录或数据。namespace `luban53` 与自建容器已按脚本删除。

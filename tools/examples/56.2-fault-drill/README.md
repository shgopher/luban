# 56.2 故障演练：阶段打分、覆盖度与 Chaos Mesh 实操

对应书稿：[56.2 故障演练](../../../v2/L5-工程效能/56-稳定性工程/56.2-故障演练.md)。

## 目录

- `principle/drill.go` —— 原理版评分器（40 行，只依赖标准库）：四阶段 PASS / WARN / FAIL + 180 天覆盖度。
- `production/app.yaml` —— 被演练的 `order-svc`（2 个 nginx:1.27-alpine Pod + NodePort 30080 的 Service + `drill` 命名空间）。
- `production/podchaos-failure.yaml` —— 场景 A：`pod-failure`、`mode: all`、`duration: "3m"`。
- `production/podchaos-kill.yaml` —— 场景 B：`pod-kill`、`mode: all`。
- `production/podchaos-bad-selector.yaml` —— 失败路径一：`labelSelectors` 写成 `app: order-svc-typo`，注入不会生效。
- `production/drill.sh` —— 演练记录器：基线探活 → apply → 探到首个非 200（发现）→ 读 `Selected`/`AllInjected` → 观察窗口（自愈则记自愈时间）→ 删 CR → 探到首个 200（恢复）。
- `raw/` —— 本轮真实回显。

## 实测环境（先远程，后回退本地 Docker）

按「优先远程 Ubuntu 服务器 + 远程 Docker，实在不行再本地 Docker」的顺序执行：

| 阶段 | 环境 | 结果 |
|---|---|---|
| 原理版 | 远程 Ubuntu 服务器，Docker 29.10.2，`golang:1.27.1-bookworm`（Go 1.27.1 linux/amd64） | 通过，回显见 `raw/principle.txt` |
| 生产版（第一次） | 同上远程服务器，`rancher/k3s:v1.28.2-k3s1` + Helm v3.16.3 + Chaos Mesh chart 2.8.8 | **未完成**：服务器总内存 1968 MB / 1 核，且已有并行任务的 `k3s-test` 容器占约 460 MB；`helm install` 装 CRD 时超时，随后 k3s apiserver 出现 `TLS handshake timeout` 与 `127.0.0.1:6444 ... i/o timeout`，无法完成安装。已将本轮创建的 `luban562-k3s`/`luban562-go` 容器、`luban562-net` 网络与 `/root/luban562` 目录全部清理 |
| 生产版（回退） | 本地 Docker Desktop（Docker 29.9.2，4 GB 内存 / 8 核，arm64），`rancher/k3s:v1.28.2-k3s1`（arm64）+ Helm v3.16.3 + Chaos Mesh chart 2.8.8 | 通过，回显见 `raw/production-*.txt` |

生产版版本钉死：

- k3s：`rancher/k3s:v1.28.2-k3s1`（`kubectl get nodes` 显示 `v1.28.2+k3s1`，容器运行时 `containerd://1.7.6-k3s1`）
- Helm：`v3.16.3+gcfd0749`；kubectl client：`v1.36.1`
- Chaos Mesh：chart `2.8.8`，镜像 `ghcr.io/chaos-mesh/chaos-mesh:v2.8.8`、`ghcr.io/chaos-mesh/chaos-daemon:v2.8.8`
- 被演练服务：`nginx:1.27-alpine`，2 副本，Service NodePort `30080`
- 本地 macOS 记录脚本：bash 3.2、curl、perl `Time::HiRes`、jq

## 原理版：怎么跑

```bash
# 远程 Ubuntu 服务器（本轮实际执行的方式）
docker run -d --name luban562-go -v /root/luban562:/w -w /w golang:1.27.1-bookworm sleep infinity
docker exec luban562-go sh -c 'go version; gofmt -l principle/drill.go; go run principle/drill.go'
```

`gofmt -l` 无输出（已格式化）。本轮真实输出见 `raw/principle.txt`：

```text
发现：目标 120s，实际 90s → PASS
决策：目标 300s，实际 500s → FAIL
执行：目标 600s，实际 540s → PASS
验证：目标 300s，实际 360s → WARN
总耗时 1490s / RTO 1800s，通过=false
主库故障：上次 12 天前 → ok
机房断电：上次 220 天前 → 已过期
缓存全挂：上次 95 天前 → ok
消息积压：上次 400 天前 → 已过期
证书过期：从未演练
有效覆盖 2/5
```

## 生产版：怎么跑（本地 Docker Desktop）

```bash
docker network create luban562-net
docker run -d --name luban562-k3s --privileged --network luban562-net \
  -p 127.0.0.1:16443:6443 -p 127.0.0.1:30080:30080 \
  -v luban562-k3s-data:/var/lib/rancher/k3s \
  rancher/k3s:v1.28.2-k3s1 server --disable=traefik --disable=servicelb \
  --disable=metrics-server --write-kubeconfig-mode=644

# kubeconfig 里的 6443 换成映射到本机的 16443（证书包含 127.0.0.1）
docker exec luban562-k3s cat /etc/rancher/k3s/k3s.yaml \
  | sed 's#https://127.0.0.1:6443#https://127.0.0.1:16443#' > /tmp/luban562-kubeconfig
export KUBECONFIG=/tmp/luban562-kubeconfig

helm repo add chaos-mesh https://charts.chaos-mesh.org
helm install chaos-mesh chaos-mesh/chaos-mesh -n chaos-testing --create-namespace \
  --version 2.8.8 --timeout 10m \
  --set chaosDaemon.runtime=containerd \
  --set chaosDaemon.socketPath=/run/k3s/containerd/containerd.sock \
  --set dashboard.create=false --set dnsServer.create=false

cd production
kubectl apply -f app.yaml
kubectl -n drill get pods,svc
```

然后依次跑：

```bash
./drill.sh podchaos-failure.yaml 20      # 场景 A：持续故障，20 秒观察窗口后删除 CR
./drill.sh podchaos-kill.yaml 10         # 场景 B：杀 Pod，看自愈
./drill.sh podchaos-bad-selector.yaml 5  # 失败路径：selector 写错，exit 2
```

**注意：`drill.sh` 默认探活地址是 `http://127.0.0.1:30080`（NodePort 映射到本机），计时用 `perl -MTime::HiRes=time`，在 macOS 与带 perl 的 Linux 上都可运行；换地址用 `DRILL_URL=...`。**

收尾（可退，本轮实际执行并记录于 `raw/production-cleanup.txt`）：

```bash
helm uninstall chaos-mesh -n chaos-testing
kubectl delete namespace drill
docker rm -f luban562-k3s
docker network rm luban562-net
docker volume rm luban562-k3s-data
```

## 本轮真实回显与结论

| 文件 | 内容 | 关键数字 |
|---|---|---|
| `raw/principle.txt` | 原理版评分器 | 决策 500s > 450s 判 FAIL；总耗时 1490s ≤ 1800s 仍判未通过；覆盖 2/5=40% |
| `raw/production-env.txt` | 生产版环境与 Pod/节点状态 | k3s v1.28.2+k3s1，Chaos Mesh 3 个 controller-manager + 1 个 chaos-daemon 均为 Running |
| `raw/production-failure.txt` | 场景 A：`pod-failure`、`mode: all`、`duration: "3m"` | `Selected=True AllInjected=True`；发现 T+0.50s；T+22.34s 中止；中止后 0.57s 恢复 200 |
| `raw/production-kill.txt` | 场景 B：`pod-kill`、`mode: all` | `Selected=True AllInjected=True`；发现 T+0.84s；T+2.45s 自愈恢复 200（无人工干预） |
| `raw/production-bad-selector.txt` | 失败路径一：selector 写错 | `Selected=False AllInjected=False`；8s 内无失败请求；`exit=2`（演练无效，不是 PASS） |
| `raw/production-failure-state.txt` | 注入中状态快照 | Pod 仍显示 `1/1 Running`，但 `curl HTTP 000`；conditions：Selected/AllInjected=True，AllRecovered/Paused=False |
| `raw/production-cleanup.txt` | 可退清理 | 卸载 release、删除 namespace、容器、网络、卷均成功 |

## 口径说明

- 这些秒数（0.50s / 0.57s / 0.84s / 2.45s 等）受探活间隔（100ms）、进程启动与调度影响，每次运行会小幅浮动；正文写的是本轮最后一次运行的值，前几次运行见正文说明（0.31s、0.46s）。
- `drill.sh` 测的是「机器侧」时间：注入到首个非 200 响应（发现）、删除 CR 到恢复 200（中止 / 回滚耗时）。真实演练的「决策」由人做出，脚本只打 `T+指挥中止` 的时间戳。
- 原理版的 120/300/600/300 秒是评分规则的演示数据；生产版的数字是另一组实测数据，两者不是同一组输入。
- 本地 Docker 上保留的 `ghcr.io/chaos-mesh/*:v2.8.8`、`rancher/k3s:v1.28.2-k3s1`、`nginx:1.27-alpine` 镜像未删除（可能是并行任务也会复用的公共镜像）；本轮创建的容器、网络、卷均已删除。
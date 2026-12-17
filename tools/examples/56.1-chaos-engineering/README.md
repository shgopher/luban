# 56.1 混沌工程 示例

对应正文：[56.1 混沌工程](../../v2/L5-工程效能/56-稳定性工程/56.1-混沌工程.md)

## 目录

- `principle/main.go`：原理版，仅用 Go 标准库起一个本地 HTTP 服务，演示“稳态假设 → 注入 → 错误率越线中止”的判定逻辑。
- `production/chaos/order-delay.yaml`：生产版 Chaos Mesh `NetworkChaos` 清单，对 `prod` 命名空间中标签 `app: nginx` 的 Pod 注入 200ms 延迟（抖动 50ms），持续 180 秒。
- `production/chaos/wrong-selector.yaml`：失败路径 1，把 selector 写成不存在的 `app: order`，用于验证 `Selected=False`。
- `production/run.sh`：生产版复现脚本（创建 `prod` 命名空间、nginx 与 curl Pod、测基线/注入/恢复/错 selector）。
- `raw/`：实跑原始输出与环境记录。

## 原理版跑法

前置：本机有 Docker。

```bash
cd principle
docker run --rm -v "$PWD/main.go":/main.go:ro -w / golang:1.24-alpine go run /main.go
```

真实输出见 `raw/04-principle-local-docker.txt`（Go 1.24.13，linux/arm64）；远程 Ubuntu Docker 的实跑见 `raw/03-principle-remote-docker.txt`（linux/amd64）。错误率与中止时刻一致；毫秒耗时会随机器负载抖动。

## 生产版跑法

前置：一个可用的 Kubernetes 集群（本地验证用的是 Docker 中的单节点 k3s v1.28.2）以及 Helm、kubectl。Chaos Mesh 固定 v2.8.8；k3s 使用 containerd，安装时必须指定：

```bash
helm repo add chaos-mesh https://charts.chaos-mesh.org
helm repo update
helm install chaos-mesh chaos-mesh/chaos-mesh -n chaos-mesh --create-namespace \
  --version 2.8.8 --set chaosDaemon.runtime=containerd \
  --set chaosDaemon.socketPath=/run/k3s/containerd/containerd.sock
```

然后执行 `bash production/run.sh`（脚本内使用 `KUBECONFIG` 指向当前集群）。实测结果：

- 基线 10 次平均 1.1 ms；注入后 `Selected=True / AllInjected=True`，10 次平均 403.8 ms；删除 CR 后回到 1.1 ms。
- 失败路径 1（selector 写错）：`Selected=False / AllInjected=False`，事件 `Failed to select targets: no pod is selected`，耗时仍在 1.4–3.7 ms。
- 失败路径 2（中止）：注入期间 3 次 398.0/412.2/492.9 ms，删除 CR 后 1 秒再测 3 次 4.3/2.1/0.9 ms。

原始输出见 `raw/01-production-run.txt`、`raw/02-abort.txt`；环境见 `raw/05-cluster-env.txt`。

## 会漂的数

- 请求毫秒耗时（受机器负载、调度影响），错误率、选中状态、注入恢复结论不变。
- 生产版镜像使用固定 tag（`nginx:1.27-alpine`、`curlimages/curl:8.11.1`），若拉取失败需检查网络或镜像仓库。

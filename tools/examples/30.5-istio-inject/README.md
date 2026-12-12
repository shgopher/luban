# 30.5 Istio 注入与重试闭环（装 → 起 → 连 → 验 → 退）

对应正文：`v2/L2-架构风格/30-微服务/30.5-Service-Mesh与Sidecar.md` 的「落地」段。
全部回显见 `raw.txt`（阿里云 ECS / Ubuntu 24.04.1 / 内核 6.8.0-48-generic / x86_64 / 1 vCPU / 1968 MB，2026-12-12）。

## 文件

| 文件 | 作用 |
|---|---|
| `istio-operator.yaml` | 压内存安装：istiod requests 256Mi、关自动扩缩、不装 ingress gateway |
| `shop.yaml` | 起：shop 命名空间（打注入标签）+ server/client 两个 Deployment + Service |
| `vs-retry.yaml` | 验：VirtualService，`retries.attempts=2, retryOn: 5xx` |
| `run.sh` | 一条命令跑完五步（自动检测 k3s / istioctl 缺失时先装） |
| `raw.txt` | 本次真机逐条回显 |

## 一条命令

```bash
./run.sh          # 全流程：装 → 起 → 连 → 验 → 退，日志同时落到 run.log
```

分步手动跑的话按 `raw.txt` 的节次顺序执行即可，关键命令：

```bash
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml   # k3s 必须，否则 istioctl 找不到集群
istioctl install -f istio-operator.yaml -y
kubectl apply -f shop.yaml && kubectl wait -n shop --for=condition=ready pod --all --timeout=180s
kubectl apply -f vs-retry.yaml && sleep 12     # xDS 下发实测约 10 s，不等够会误判策略没生效
istioctl uninstall --purge -y && kubectl delete ns shop
```

## 五步判据（对齐正文表格）

| 步 | 判据 | 失败时看什么 |
|---|---|---|
| 装 | `kubectl get pods -n istio-system` 里 istiod `1/1 Running` | 1968 MB 机器上 `0/1 Pending` = 忘了压内存（operator 里 256Mi 那三行）；`localhost:8080 connection refused` = 没设 `KUBECONFIG` |
| 起 | Pod `READY 2/2`；`istio-proxy` 在 `.spec.initContainers` 且 `restartPolicy: Always` | 查 `.spec.containers` 看不到 proxy 是正常的（native sidecar），别误判没注入 |
| 连 | 响应头有 `server: envoy`、`x-envoy-upstream-service-time`；body 里上游收到 `x-forwarded-client-cert`（SPIFFE 身份） | 三个证据缺一 = 流量没过 sidecar，查命名空间 `istio-injection` 标签 |
| 验 | 无 VS 一次 500（`x-envoy-attempt-count: 1`）；上 VS 后 200（attempt-count: 3，server 日志 3 条 hit） | 只有 1 条 hit = 策略没下发，多等 10 s 再试；attempt-count 恒 1 = `retryOn` 写错 |
| 退 | `istioctl uninstall --purge` 后 istio CRD/webhook 计数为 0，ns shop NotFound | 只删 Pod/namespace 会留 webhook，后续建 Pod 被拦——必须 `--purge` |

## 实验拓扑

```
client (python, sleep) ── sidecar ──► server:8080 (python 计数器)
                                        GET /work  前两次 500、第三次 200
                                        GET /reset 清零
```

server 的计数逻辑就是重试实验的传感器：重试真发生时 `/work` 一次调用会留下 3 条 `hit` 日志。

## 环境限制与坑（正文「已知风险」的出处）

1. **istiod 默认 `requests.memory=2Gi`**：1968 MB 的机器装完永远 `0/1 Pending`，必须压到 256Mi。
2. **k3s 的 kubeconfig 在 `/etc/rancher/k3s/k3s.yaml`**：不设 `KUBECONFIG` 时 istioctl 报 `dial tcp [::1]:8080: connection refused`。
3. **xDS 下发约 10 s**：`kubectl apply` 完 VirtualService 立刻打流量还是旧策略。
4. **卸载必须 `--purge`**：只删 Pod/命名空间会留 `istio-sidecar-injector` webhook，之后任何打了注入标签的命名空间建 Pod 都会被拦。
5. **镜像约 1 GB**（pilot + proxyv2），磁盘预留 3 GB。
6. 本机是 macOS 时不要在本机跑——Docker Desktop 的 LinuxKit 内核不适合跑 k8s + Istio；用 Linux 主机/虚拟机/云主机。

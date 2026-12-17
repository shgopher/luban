# 7.23 自动扩缩：HPA、VPA、cluster-autoscaler

对应：[7.23 自动扩缩：HPA、VPA、cluster-autoscaler](../../../v2/L0-运行时底座/7-容器编排/7.23-自动扩缩-HPA-VPA与cluster-autoscaler.md)

本目录给两层演示：`main.go` 是不依赖集群的原理版，用 Go 演示 HPA 的副本公式与 10% 容差、VPA 的 P50/P90/P95 分位、cluster-autoscaler 先填现有余量再按节点可分配量补节点的估算；`production/verify.sh` 是生产版，在 kind v1.31.0 上装 metrics-server v0.9.1，实跑 HPA 扩容、缺 `resources.requests.cpu` 的失败路径，再装 VPA chart 5.2.2（app 1.7.1）以 `updateMode: Off` 拿到真实推荐值。

## 跑法

原理版：

```bash
cd tools/examples/7.23-autoscaling
go run main.go
```

生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2，单核 2G 测试机；新建 kind 集群 `luban723-auto`，结束时清理）：

```bash
KIND=/opt/luban723/kind KUBECTL=/opt/luban723/kubectl HELM=/opt/luban723/helm sh production/verify.sh
```

## 真实输出

见 [raw.txt](raw.txt)。要点：

- 原理版：HPA `当前=1 利用率=220% 目标=50%` → 比例 4.40 → 5 封顶 max=4；VPA 样本 `[5 6 7 8 9 10 12 14 16 90]` → `下限(P50)=9m 目标(P90)=16m 上限(P95)=90m`；待调度 800m、现有余量 700m → 新增 1 台。
- HPA 正常：metrics-server 就绪后 `kubectl top nodes` 有数；`cpu-burner`（busybox 死循环，requests 5m / limits 10m，min 1 max 4 target 50%）显示 `cpu: 220%/50%`，`describe hpa` 里 `220% (11m) / 50%`，`SuccessfulRescale New size: 4`，Deployment 变 `4/4`；同时 `ScalingLimited True TooManyReplicas`。
- HPA 失败路径一：`no-request` 容器没写 CPU request，`TARGETS cpu: <unknown>/50%`，事件 `missing request for cpu in container app of Pod ...`。
- HPA 失败路径二：metrics-server 刚装好、指标未出全时事件 `unable to get metrics for resource cpu: no metrics returned from resource metrics API`，随后自动恢复。
- VPA：`vpa-target Off CPU 93m MEM 100Mi PROVIDED True`；`Recommendation` 里 Target `Cpu: 93m`、`Memory: 100Mi`，Uncapped Target `93m`。当前 Deployment requests 5m/32Mi、limits CPU 80m——推荐目标已超过 limit，Off 不改 Pod，切 Auto 会重建 Pod。
- cluster-autoscaler：kind 没有云厂商节点组 API，未实跑；正文明确标「未验证 + 缺什么条件」。

## 浮动说明

- 测试机只有 1 核，首次 `requests.cpu=100m`、`limits.cpu=200m` 时 Pod 一直 Pending（`1 Insufficient cpu`），改成 5m/10m 才跑出扩容；正常多核集群不需要调这么小。
- metrics-server 用 latest 清单实际装到 v0.9.1；kind 的 kubelet 证书不自签，清单里要补 `--kubelet-insecure-tls`。
- VPA chart 默认三个组件各 50m request，在 1 核测试机排不下（首次 `helm install --wait` 超时）；实跑时只保留 recommender 并把 request 降到 20m。正常集群直接装 chart 即可，不需要降配。
- HPA 的 220% 与 11m 会随 busybox 调度抖动略有变化；期望副本数仍由 `ceil(1×220/50)=5` 封顶到 4。

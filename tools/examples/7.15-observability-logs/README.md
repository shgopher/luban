# 7.15 监控与日志：观测链路地图

对应：[7.15 监控与日志](../../../v2/L0-运行时底座/7-容器编排/7.15-监控与日志.md)

本目录给出两层演示：`main.go` 是不依赖 K8s 的原理版，按 URL 前缀判断请求交给谁，并把 `501484m` 折成每秒请求数，回答「为什么先看路径与量纲」；`production/log-pods.yaml` 是生产版，在真实 kind 集群里装 metrics-server、建两个日志 Pod，回答「真实回显长什么样」。两层共用同一组判断：聚合路径归后端、普通路径归 apiserver，日志起点是 stdout。

环境：远程 Ubuntu（内核 6.8.0-48-generic，Docker 29.10.2）上的 kind 双节点集群 `d78`，控制面容器 `d78-control-plane`，工作节点 `d78-worker`，K8s v1.31.0；metrics-server 钉在 `registry.k8s.io/metrics-server/metrics-server:v0.7.2`，日志 Pod 用 `busybox:1.36`。原理版本次也在远程 Docker 的 `golang:1.24-alpine` 里跑。

## 跑法

原理版（远程 Docker；本次用的容器名是 `luban715-principle-20261215`，跑完保留，未删除）：

```bash
scp main.go root@<你的远程机>:/tmp/luban715-main.go
ssh root@<你的远程机> \
  'docker run --name luban715-principle-20261215 \
   -v /tmp/luban715-main.go:/src/main.go:ro -w /tmp golang:1.24-alpine \
   sh -c "cp /src/main.go . && go vet main.go && go run main.go"'
```

生产版（复用远程已有 kind 集群，只新建 `luban715` 命名空间与 metrics-server 相关对象）：

```bash
# 下载固定版本清单，并给 kind 加 --kubelet-insecure-tls
curl --noproxy '*' -fsSL -o /tmp/luban715-metrics-server-v0.7.2.yaml \
  https://github.com/kubernetes-sigs/metrics-server/releases/download/v0.7.2/components.yaml
cp /tmp/luban715-metrics-server-v0.7.2.yaml /tmp/luban715-metrics-server-kind.yaml
sed -i '/--metric-resolution=15s/a\        - --kubelet-insecure-tls' /tmp/luban715-metrics-server-kind.yaml
ssh root@<你的远程机> 'docker exec -i d78-control-plane kubectl apply -f -' \
  < /tmp/luban715-metrics-server-kind.yaml

# 建日志验证 Pod
ssh root@<你的远程机> 'docker exec -i d78-control-plane kubectl apply -f -' \
  < production/log-pods.yaml
```

未执行的可丢弃集群命令（远程已有 `d78`，不另起集群）：

```bash
kind create cluster --name luban715 --image kindest/node:v1.31.0 --wait 0s
docker exec -i luban715-control-plane sh -s < production/log-pods.yaml
```

## 真实输出

- [principle-raw.txt](principle-raw.txt)：三条路径分别落到 `metrics-server (aggregated)`、`custom-metrics-adapter (aggregated)`、`kube-apiserver (local)`；`501484m -> 501.484 req/s`，对目标 100 是 `5.015x`；40×3×10 MB 的日志量级是 `1.20 GB`。
- [raw.txt](raw.txt)：安装前的真实失败回显 `error: Metrics API not available` 与 `apiservices ... not found`；安装后 `v1beta1.metrics.k8s.io` 的 `Available=True / all checks passed`，`kubectl top nodes` 给出 CPU/内存数值，`kubectl get --raw` 返回 `NodeMetricsList`。
- [raw2.txt](raw2.txt)：`kubectl logs log-stdout` 显示 20 行 stdout；`exec cat /data/app.log` 显示另外 20 行文件日志；`logs log-sidecar -c app` 为空，`-c sidecar` 显示 tail 出来的 20 行。
- [raw3.txt](raw3.txt)：节点上的文件证据——stdout 的 `0.log` 为 20 行 1100 B，`emptyDir` 里的 `app.log` 为 20 行 260 B；sidecar 的 `emptyDir` 文件 20 行 360 B，sidecar stdout 的 `0.log` 20 行 1157 B；`df -h /var/log/pods` 指向 `/dev/vda1`，39G 中已用 19G。
- [raw4.txt](raw4.txt) 与 [raw5.txt](raw5.txt)：版本、APIService 关键字段、`top pods` 抽样与 metrics-server 的启动参数（含 `--kubelet-insecure-tls`）。
- [raw6.txt](raw6.txt)：apiserver 静态 Pod 里的 requestheader / proxy-client 参数真实取值。

## 浮动说明

- CPU、内存、`kubectl top` 数值与 Pod UID 每次运行都会变；raw 文件保留的是 2026-12-15 当次回显，可复跑但数字会漂。稳定的判据是 API 路径、字段名与报错文本。
- `501484m` 的 `m = 1/1000` 按 Kubernetes Quantity 官方定义；本次没有部署 Prometheus Operator、prometheus-adapter 与示例应用，custom metrics 的采集与 HPA 真扩容**未验证**，缺这三套清单与镜像。
- kind 里加了 `--kubelet-insecure-tls` 只为绕过自签证书；生产集群应改用正规证书与 `--requestheader-*` 参数，不能直接照搬这个开关。
- 日志 `10Mi` 轮转是 kubelet 默认 `containerLogMaxSize`，默认保留份数 `containerLogMaxFiles=5`；原理版取 3 份只是为了算整倍数，不是默认值。
- **没有删除远程任何既有内容。** 本次新建并保留：`luban715` 命名空间及其中两个 Pod；`kube-system` 里的 metrics-server Deployment、Service、APIService、ServiceAccount、ClusterRole、ClusterRoleBinding、RoleBinding；远程 `/tmp/luban715-*` 清单与 `main.go`；退出状态的容器 `luban715-principle-20261215`。需要清理时由使用者自行执行 `kubectl delete ns luban715`、`kubectl delete -f /tmp/luban715-metrics-server-kind.yaml` 与 `docker rm luban715-principle-20261215`。

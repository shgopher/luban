# 7.12 何时不该用 K8s：决策脚本与集群自查

对应：[7.12 何时不该用 K8s](../../../v2/L0-运行时底座/7-容器编排/7.12-何时不该用K8s.md)

本目录给出两层演示：`main.go` 是不依赖集群的原理版决策脚本；集群自查命令是生产版，在真实 Kubernetes 集群上只读运行。

## 跑法

原理版（本机有 Docker 时）：

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.24-alpine go run main.go
```

本次实测在远程 Ubuntu 24.04.1 / Docker 29.10.2 上执行 `docker run --rm golang:1.24-alpine ... go run /tmp/main.go`，容器退出即删除，未改动服务器既有内容。

生产版（需要一个可访问的集群；下面是本次实测所在集群的形式）：

```bash
kubectl get deploy -A --no-headers | wc -l
kubectl get deploy -A --no-headers | awk '$1 !~ /^(kube-system|local-path-storage|kube-public|kube-node-lease)$/' | wc -l
kubectl top nodes
kubectl get pod -A --no-headers | grep -i pending
kubectl describe node d78-control-plane | grep -A 16 "Allocated resources"
```

本次在远程 kind 集群（Kubernetes v1.31.0，节点 `d78-control-plane` / `d78-worker`）上通过 `docker exec -i d78-control-plane sh` 只读运行，未创建、未删除任何集群资源。

## 真实输出

见 [raw.txt](raw.txt)。三组决策分数为 0 / 4 / 8；集群里全部 Deployment 为 6、排除系统命名空间后业务 Deployment 为 3；`kubectl top nodes` 返回 `error: Metrics API not available`。

## 浮动说明

- 决策脚本的三组输入写死在 `main.go`，输出固定；改参数后分数会变。
- 集群里的 Deployment 数量、命名空间和 Pod 状态随实验变化，重跑时数字可能不同；`raw.txt` 保留的是 2026-12-15 当次回显。
- `kubectl top nodes` 的报错取决于是否安装 metrics-server；装好后该命令会输出各节点 CPU / 内存使用量。

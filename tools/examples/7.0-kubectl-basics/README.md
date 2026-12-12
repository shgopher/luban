# 7.0 kubectl 上手：Pod / Deployment / Service（可复跑示例）

本目录是 `v2/L0-运行时底座/7-容器编排/7.0-kubectl上手.md` 的证据区。所有回显在 macOS / darwin-arm64 上真实跑出，存于 [raw.txt](raw.txt)；每条命令都能用 [run.sh](run.sh) 重跑。

## 环境

| 项 | 值 |
|---|---|
| Docker | 本机 Docker Desktop（kind 的控制面就是一个容器） |
| kind | v0.33.0（go1.27.1 darwin/arm64） |
| kubectl 客户端 | v1.36.1（Kustomize v5.8.1） |
| 集群节点 | kindest/node:v1.37.0，containerd 2.3.4，Debian 13，Linux 7.0.14-linuxkit (arm64) |
| 业务镜像 | `demo/svc:1.0` 与 `demo/svc:1.1`，来自 [`../6.0-docker-run`](../6.0-docker-run/README.md) |

节点镜像与客户端差一个大版本（1.37 vs 1.36）仍能工作，但生产上应配成同一代；这里是为了用上当前 kind 默认能拉到的节点镜像。

## 一条命令复跑

```sh
# 一次性准备（本机没装过的话）
go install sigs.k8s.io/kind@v0.33.0          # 或按 kind 官网下载二进制
docker build -t demo/svc:1.0 ../6.0-docker-run
docker build -t demo/svc:1.1 ../6.0-docker-run   # 源码里带 VERSION 的构建参数，见那个目录的 build.sh

# 跑全套（会建/复用名为 d70 的 kind 集群，清理时只删 namespace demo）
export KUBECONFIG="$(kind get kubeconfig --name d70 > /tmp/k7 kubeconfig; echo /tmp/k7)"  # 首次建集群后
./run.sh > raw.txt 2>&1
```

更稳妥的做法是把 kubeconfig 单独导出：`kind get kubeconfig --name d70 > /tmp/k7`，然后 `export KUBECONFIG=/tmp/k7`。`run.sh` 会先 `kind create cluster`（已存在则复用），脚本内部用到 kind 时需保证它在 `PATH` 上。

## 脚本跑的 10 段（对应正文的小节）

0. **版本**：kind / kubectl / Kustomize / 节点镜像版本。
1. **起集群**：`kind create cluster --name d70 --image kindest/node:v1.37.0`，`kubectl cluster-info`、`get nodes -o wide`。
1b. **载入镜像**：`kind load docker-image demo/svc:1.0/1.1 --name d70`。kind 没有本地 registry，宿主镜像要显式塞进节点。
2. **第一个对象**：`kubectl create deployment skel ... --dry-run=client -o yaml` 生成字段骨架；apply namespace 与最小 Deployment；`get deploy,rs,pods`；describe；**裸 Pod 对照实验**（`kubectl run solo` 删了没人补）；`kubectl get pods -v=8` 把底层 HTTP 请求打出来。
3. **看状态**：describe pod 的 Conditions；logs（`Found 2 pods, using pod/...`）；exec 看到 PID 1 与 exec 出来的进程。
4. **Service**：`kubectl apply -f manifests/20-service.yaml`；`get svc` 的 ClusterIP；EndpointSlice 的两个 Pod IP；集群内用短名 `demo` 和全名 `demo.demo.svc.cluster.local` 访问；`kubectl port-forward svc/demo 18080:80` 从宿主访问。
5. **自愈**：删一个 Pod 计时（到「旧 Pod 消失 + 两个新副本 Ready」为 **1.04 s**）；`kubectl-watch` 程序输出的 11 条 ADDED / MODIFIED / DELETED 事件。`5b` 是 scale 到 3 再缩回 2。
6. **滚动更新与回滚**：`set image` 到 1.1，墙钟 **0.97 s**；`get rs` 看两个 ReplicaSet 并存；`rollout history`（CHANGE-CAUSE）；`rollout undo`。
7. **生产版清单**：apply `30-deployment-prod.yaml`（资源额度 / 探针 / 滚动参数 / 安全上下文），再 apply 一次得到 `unchanged`；`exec ... id` 与 `touch /tmp/x` 验证加固；`kubectl explain` 查字段。
8. **五条失败路径**：① ImagePullBackOff（tag 9.9）② 起来就退出（`Error` + `Back-off`）③ 要 4 核 / 8Gi 导致 Pending（FailedScheduling）④ Service selector 写错 → endpoints 变 `<unset>`、集群内 `Connection refused` ⑤ 探针端口写错 → 新 Pod 一直 `Running` 但不 Ready，`rollout` 超时。
9. **收尾**：删 namespace；集群保留，可用 `kind delete cluster --name d70` 彻底清掉。

## 关键数字（每次跑会漂，量级不会）

- 自愈：实测 1.04 s / 0.97 s（单节点 + 已缓存镜像）；watch 事件从删除指令发出后约 2 s 内走完 Pending → Running → Failed → DELETED。
- 滚动更新：0.97 s（两个副本）。端口、Pod 名、ClusterIP、resourceVersion 每次不同。
- `run.sh` 用 namespace `demo` 做全部实验；先删 namespace 再跑，保证从头开始。脚本不会删集群。

## 已知环境坑（都记在正文）

- macOS 宿主开了代理时，`kind create cluster` 会把 `HTTP_PROXY` 等带进节点容器，导致容器内拉镜像走代理失败。建集群前用 `env -u HTTP_PROXY -u HTTPS_PROXY -u http_proxy -u https_proxy kind create cluster ...`。
- kind 的节点镜像 `kindest/node:v1.37.0` 在 Docker Hub 上，能匿名拉取；`kindest/node:v1.36.1` 之类的旧标签未必有。
- `kubectl -n demo exec deploy/demo -- ps -ef` 能看到 PID 1 是 `/app`、exec 出来的 `ps` 是另一个 PID；但 macOS 宿主上 `ps` 看不到容器里的进程——它们在 kind 的 Linux 虚拟机里。
- `kubectl -n demo logs deploy/demo` 在多副本时会打印 `Found 2 pods, using pod/<name>`，只取其中一个；要全量得按 label 取或用日志系统。
- 对 Pending 的 Pod 做 `port-forward` 会报 `error: unable to forward port because pod is not running. Current status=Pending`。

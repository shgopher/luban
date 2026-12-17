# 7.3 Service 与 Ingress · 示例区

两层演示，结构相同：3 个就绪 Endpoint / 1 个未就绪 Pod，原理版算概率阶梯，生产版在真 kind 集群里看 Service、EndpointSlice、DNS、iptables 与 Ingress。

| 层 | 目录 | 回答什么 | 依赖 |
|---|---|---|---|
| 原理版 | `principle/main.go` | iptables 概率阶梯为什么是 1/3、1/2、余下全部；就绪过滤为什么让未就绪 Pod 拿 0 条连接 | 仅 Go，不装 K8s |
| 生产版 | `production/run.sh` + `manifests/*.yaml` | 真集群里 Pod / Service / EndpointSlice / DNS / iptables / Ingress 长什么样，三条失败路径与回滚 | Docker + kind v0.26.0 + kindest/node:v1.31.0 + kubectl v1.36.1 + ingress-nginx v1.11.2 |

## 原理版

```bash
cd principle && go vet main.go && go run main.go
```

固定输入、无随机数，本机 Go 1.27.1 / darwin-arm64 与远程 Ubuntu 24.04.1 / Go 1.24.5 / linux-amd64 输出逐字一致：

```text
账1 27 条新连接，3 个 Endpoint（整数取整）
正确阶梯 1/3 → 1/2 → 余下: A=9 B=9 C=9 漏掉=0
三条全写 1/3:            A=9 B=6 C=4 漏掉=8
账2 selector 选中 3 个 Pod，其中 web-b 未就绪
EndpointSlice: [10.244.0.5:80 10.244.0.7:80]
12 条连接: A=6 B=6 C=0（web-b 不在名单里）
```

原始回显：`raw/principle-local.txt`、`raw/principle-remote.txt`（两文件 sha1 同为 `7ea7bb2e25386bdf6c57c0b2290ada0d95a2fadf`）。

## 生产版

本机 macOS arm64 Docker Desktop 真跑：kind v0.26.0 + `kindest/node:v1.31.0`（K8s v1.31.0）+ kubectl v1.36.1 + ingress-nginx 控制器 v1.11.2。脚本只操作自建命名空间 `d73-demo`，只删自己创建的对象。

前置（一次性）：

```bash
kind create cluster --name d73local --image kindest/node:v1.31.0 --wait 120s
kind get kubeconfig --name d73local > /tmp/kubeconfig-d73local
export KUBECONFIG=/tmp/kubeconfig-d73local

# ingress-nginx v1.11.2（kind provider 清单），节点打 ingress-ready 标签
kubectl label node d73local-control-plane ingress-ready=true --overwrite
kubectl apply -f ingress-nginx-kind.yaml
kubectl -n ingress-nginx rollout status deploy/ingress-nginx-controller --timeout=180s

# 节点里要有 nginx:1.27-alpine 与 busybox:1.36
kind load docker-image nginx:1.27-alpine busybox:1.36 --name d73local
```

> Docker Desktop 上若 `docker save` 产出多平台 OCI index 而 `kind load` 报 `content digest ... not found`，可只保留 arm64 manifest 后 `ctr --namespace=k8s.io images import`，再 `ctr images tag` 成 `docker.io/library/<name>:<tag>`；这是本机实测遇到的保存/导入细节，不影响清单内容。

跑：

```bash
cd production
bash -n run.sh
bash run.sh
```

脚本按顺序输出：ENV / Pod 与 Service / EndpointSlice / DNS 四类记录 / 三种 Service 真请求 / hairpin 自访问 / iptables 三笔账（`3 / 3 / 6`、`0.33333333349`、`0.50000000000`、NodePort 与 `0x4000` SNAT）/ Ingress 路由（`/`→`web-ok`、`/api`→`api-ok`、未知域名 404）/ 三条失败路径（readiness 未过→`ready: false` 与 `Connection refused`；`ingressClassName: nginx-typo`→404；删后端 `api` Service→503，回滚→`api-ok`）/ 清理自建命名空间。

原始回显：`raw/production-local.txt`（sha1 `761a09b8…`）。会漂的字段：Pod 名、Pod IP、ClusterIP、服务 IP、KUBE-SVC/KUBE-SEP 链哈希；稳定的是 `3/3/6`、两个 probability、三条失败路径的状态码/报错与清理结果。

## Ingress TLS 闭环（HTTPS 真正落地）

清单 `manifests/ingress-tls.yaml` 与脚本 `production/tls-test.sh` 补上了 `tls` 段的实测：脚本用 openssl 生成带 SAN `DNS:app.example.com` 的自签证书，`kubectl create secret tls app-tls`，应用带 `tls` 段的 Ingress，port-forward 控制器 443 后用 `curl --cacert tls.crt --resolve ...` 访问 `/`、`/api`，再用 `openssl s_client` 看服务端证书。

失败路径是删掉 Secret `app-tls`：`curl --cacert tls.crt` 报 `(60) SSL certificate problem: self-signed certificate`；加 `-k` 仍返回 200 `web-ok`，但证书变成控制器内置的 `CN = Kubernetes Ingress Controller Fake Certificate`（SAN `DNS:ingress.local`）。重建 Secret 后自动恢复。

实测环境：远程 Ubuntu 24.04.1 / Docker 29.x / kind v0.26.0 / kindest/node:v1.31.0 / kubectl v1.31.0 / ingress-nginx controller-v1.11.2；单核节点上把 controller requests 调成 cpu 10m、memory 90Mi 后调度成功（仅测试环境资源限制，不是清单本身要求）。原始回显：`raw/tls-remote.txt`。

收尾：

```bash
kind delete cluster --name d73local
```

远程 Ubuntu 24.04.1 服务器仅用于原理版交叉验证：公钥 BatchMode 登录，自建 `/root/luban73-verify-20261215/`，口令未使用、未落盘；未删除远程既有容器、镜像、文件或数据。远程根盘已满（根分区 100%，可用约 12MB→自建 kind 节点删除后 1.4GB）且节点仅 1 CPU，无法再起 ingress-nginx 控制器，因此生产版按约定回退到本机 Docker 的 kind 集群；自建 `d73` kind 集群已删除。

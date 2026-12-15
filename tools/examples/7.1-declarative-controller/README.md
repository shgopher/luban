# 7.1 声明式 API 与控制器模式：可复跑示例

对应节：[7.1 声明式 API 与控制器模式](../../../v2/L0-运行时底座/7-容器编排/7.1-声明式API与控制器模式.md)

两层演示都用「期望 3 个副本、现实从 0 开始」这一组输入，数字能对上号。

## 原理版

`principle/main.go`：58 行 Go，固定丢掉第 2 个事件，不用 K8s、不用随机数。

```sh
cd principle
go vet main.go
go run main.go > ../raw/principle-local.txt
```

真实输出在 `raw/principle-local.txt`，sha1 `f3293450596afe312c97ddaa5cad61c8a2da1337`。

交叉验证：在远程 Ubuntu 24.04.1 / Go 1.24.5 linux-amd64 上跑同一份 `main.go`，输出写到 `raw/principle-remote.txt`,与本机 Go 1.27.1 darwin-arm64 的输出 `diff` 为 0，sha1 相同。远程只新建 `/root/luban-71-verify-20261215/`，口令未使用、未落盘，公钥登录；未删远程既有内容。

## 生产版

`production/run.sh`：在真 Kubernetes 集群上跑四笔账——多写端合并、PUT 覆盖与冲突、删 Pod 后自愈、两条失败路径与回滚，外加准入默认值。

前置（版本钉死）：

- macOS 本机 Docker Desktop 29.9.2、kind v0.26.0、`kindest/node:v1.31.0`
- kubectl v1.36.1（客户端与服务端的 minor skew 超过 1，实测可工作，生产上应配对）
- 集群：`kind create cluster --name d71 --image kindest/node:v1.31.0`；kind 因沙箱权限无法写 `~/.kube/config` 时用 `kind get kubeconfig --name d71 > /tmp/luban-71-kubeconfig`

跑法：

```sh
KUBECONFIG=/tmp/luban-71-kubeconfig KCTX=kind-d71 bash production/run.sh > raw/local-production.txt 2>&1
```

脚本开头会删除并重建**自己创建的** `d71-demo` 命名空间，结尾再删掉它；不碰集群里其它对象。失败路径用 `|| true` 记录真实报错，不中断后续步骤。

`raw/local-production.txt` 里的关键回显：

```text
$ kubectl -n d71-demo get deploy api -o jsonpath='{.metadata.labels.owner}{"\n"}{.spec.replicas}{"\n"}'
bob
3
alice Apply
bob Apply
kube-controller-manager Update
$ kubectl -n d71-demo replace -f replace-bob.yaml
deployment.apps/api replaced
owner=[] replicas=1
$ kubectl apply --server-side -f deploy-alice.yaml --field-manager=alice
error: Apply failed with 1 conflict: conflict with "kubectl-replace" using apps/v1: .spec.replicas
$ kubectl -n d71-demo delete pod api-5699459f65-29vjz
pod "api-5699459f65-29vjz" deleted from d71-demo namespace
api-5699459f65-v9lt2 Running        ← 新 Pod，总数仍是 3
$ kubectl apply -f invalid.yaml
The Deployment "api-bad" is invalid: spec.replicas: Invalid value: -1: must be greater than or equal to 0
$ kubectl -n d71-demo rollout status deploy/api --timeout=12s
error: timed out waiting for the condition
api-d75db4595-jtz7j    false   ErrImagePull
restartPolicy=Always serviceAccountName=default
```

## 浮动说明

- Pod 随机后缀、节点 AGE、watch 事件到达顺序会随重跑变化；判定用的是副本数、manager 名字、回显文案和最终状态，不是后缀本身。
- `rollout status` 的等待行数会随调度快慢变化（1–4 行）；坏镜像的 `ErrImagePull` 在稍等片刻后可能变成 `ImagePullBackOff`，两者都说明镜像没拉下来。
- 原理版没有随机数和时钟依赖，输出必须逐字一致；若不一致，先确认是否改过源码或重定向时混入了 `go version` 行。

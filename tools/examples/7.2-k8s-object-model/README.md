# 7.2 K8s 对象模型 · 示例区

两层演示，输入同为「3 副本 + 改镜像 + 4 次完成 / 2 并行」：

| 层 | 目录 | 回答什么 | 依赖 |
|---|---|---|---|
| 原理版 | `principle/main.go` | 对象模型三条硬语义怎么动（认领收敛、generation 判生效、Job 差额封顶） | 仅 Go，不装 K8s |
| 生产版 | `production/run.sh` + `manifests/*.yaml` | 真集群里字段长什么样、失败时 API server 回什么、怎么退 | kind v0.26.0 + kindest/node:v1.31.0 + kubectl v1.31.0 |

## 原理版

```bash
cd principle && go vet main.go && go run main.go
```

固定输入、无随机数，本机 Go 1.27.1 / darwin 与远程 Ubuntu 24.04.1 / Go 1.24.5 / linux 输出逐字一致：

```text
账1 期望 3 副本：1 个手写 Pod 被认领，超配先删它
删除 1 个：[web-debug]
保留 3 个：[web-0 web-1 web-2]
账2 generation=3 observedGeneration=2 → 还在收敛
账3 最终 succeeded=4 active=0：completions 才是目标，parallelism 只封顶在 2
```

原始回显：`raw/principle-local.txt`、`raw/principle-remote.txt`（两文件 sha1 同为 `21b47cc…`）。

## 生产版

在远程 Ubuntu 24.04.1 上用 kind 起单节点集群，只操作自建命名空间 `d72-demo`：

```bash
export PATH=/root/luban72-verify-20261215/bin:$PATH
kind create cluster --name d72 --image kindest/node:v1.31.0 --wait 300s
kind get kubeconfig --name d72 > /root/luban72-verify-20261215/kubeconfig-d72
export KUBECONFIG=/root/luban72-verify-20261215/kubeconfig-d72
bash /root/luban72-verify-20261215/production/run.sh
```

六笔账：三层套娃与 ownerReferences、手写 Pod 被认领、改模板 generation +1 与旧 RS 保留、selector 不可变被拒、坏镜像 rollout 超时、Job 的 DESIRED 是 completions。可退：脚本末尾删自己创建的命名空间，坏部署用删除+重新 apply 上一版清单回滚。

原始回显：`raw/production-remote.txt`（135 行），关键判据 `deploy.generation=1 deploy.rs=3`、`RS web-7b657b9447 replicas=3 owner=Deployment/web`、`generation=2 observedGeneration=2`、`field is immutable`、`error: timed out waiting for the condition` + `ErrImagePull`、`DESIRED=4 PARALLELISM=2` + 自动 `controller-uid` selector、`SUCCEEDED=4`。远程只建 `/root/luban72-verify-20261215/` 与自建 kind 集群 `d72`，口令未使用、未落盘，公钥 BatchMode 登录，未删除远程既有对象。

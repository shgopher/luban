# 7.14 认证与 RBAC

对应：[7.14 认证与 RBAC](../../../v2/L0-运行时底座/7-容器编排/7.14-认证与RBAC.md)

本目录给出两层演示：`main.go` 是不依赖 K8s 的原理版，用 30 行 Go 复现 RBAC 规则匹配，回答「授权那一步到底怎么判」；`production/verify.sh` 是生产版，在真实 kind 集群（K8s v1.31.0）里建最小 Role、发真请求，回答「401/403 在真实集群里长什么样」。两层用同一条规则（`get` + `resourceNames: [app-config]`）和同一组对象名对拍。

环境：远程 Ubuntu（内核 6.8.0，Docker 29.10.2）上的 kind 集群 `d78`，控制面容器 `d78-control-plane`，K8s v1.31.0，`--authorization-mode=Node,RBAC`。原理版本机 Docker（golang:1.24-alpine）。

## 跑法

原理版（本机 Docker，容器跑完即删）：

```bash
cd tools/examples/7.14-auth-rbac
docker run --rm -v "$PWD/main.go":/src/main.go:ro -w /tmp golang:1.24-alpine \
  sh -c 'cp /src/main.go . && go vet main.go && go run main.go'
```

生产版（远程已有 kind 集群，通过 stdin 把脚本送进控制面容器，只新建 `luban714` 命名空间内的对象）：

```bash
ssh root@<你的远程机> 'docker exec -i d78-control-plane sh -s' < production/verify.sh
ssh root@<你的远程机> 'docker exec -i d78-control-plane sh -s' < production/verify2.sh
```

自己建一个可丢弃的集群也可，命令形态如下；本次**未执行**，因为远程已有 `d78` 集群，且不改动既有内容：

```bash
kind create cluster --name luban714 --image kindest/node:v1.31.0 --wait 0s
docker exec -i luban714-control-plane sh -s < production/verify.sh
```

## 真实输出

见 [principle-raw.txt](principle-raw.txt)（原理版）、[raw.txt](raw.txt) 与 [raw2.txt](raw2.txt)（生产版）。要点：

- 原理版对同一条规则输出 `get configmaps/app-config -> allow`，其余三条 `deny`；生产版真发请求，`get configmap app-config` 拿到对象，不带名字的 `get configmaps`（即 list）被 403 拒绝，两层的 allow/deny 完全对上。
- `kubectl auth can-i` 带对象名要写成 `configmap/app-config`；写成三个参数 `get configmap app-config` 会报「you must specify two arguments」。
- 三种请求的真实回显：无 token → `403 Forbidden`（`User "system:anonymous"`）；坏 token → `401 Unauthorized`；好 token 但没权限 → `403 Forbidden`；好 token 且权限匹配 → 200 拿到 ConfigMap。**401 是认证门，403 是授权门**，匿名身份走的是后者。
- `system:serviceaccount:luban714:reader` 能读 `app-config`（yes），读 `other-config`（no）、`list configmaps`（no）、`get secrets`（no）；漏掉命名空间段的假身份 `system:serviceaccount:reader` 是 no。
- RoleBinding 的 subject 写成 `kind: User, name: system:serviceaccount:wrong` 也能建成且不报错，但真实 SA 读 secrets 仍是 no——这就是「绑定看着有、权限静默不生效」。
- TokenRequest：`exp - iat = 3600` 秒，token 三段 JWT， audience 为 `https://kubernetes.default.svc.cluster.local`。
- 不声明 `serviceAccountName` 的 Pod，`.spec.serviceAccountName` 实测为 `default`。

## 浮动说明

- UID、resourceVersion、exp/iat 的具体数值随运行时间变化；raw 文件保留的是 2026-12-15 当次回显，可复跑但数字会漂。
- `system:anonymous` 能走到授权门，是因为这个 kind 集群的 apiserver 允许匿名认证；关掉匿名认证的集群里，无 token 会是 401。改判据前先看自己集群的 `--anonymous-auth`。
- `exp - iat = 3600` 是 `kubectl create token --duration=1h` 的结果；投影卷的默认时长由 `--service-account-max-token-expiration` 与 kubelet 配置决定，不同发行版可能不同。
- 清理：本次未删除远程任何既有对象；`luban714` 命名空间及其中的 SA / Role / RoleBinding / ConfigMap / Secret / Pod 都是本次新建，验证完成后保留在现场。需要清理时由使用者自行执行 `kubectl delete ns luban714`，脚本不会自动删除。

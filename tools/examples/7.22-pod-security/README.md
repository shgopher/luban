# 7.22 Pod 安全基线：PSA、securityContext、imagePullSecrets

对应：[7.22 Pod 安全基线：PSA、securityContext、imagePullSecrets](../../../v2/L0-运行时底座/7-容器编排/7.22-Pod安全基线-PSA-securityContext-imagePullSecrets.md)

本目录给出两层演示：`main.go` 是不依赖集群的原理版，用 40 行 Go 实现一个只检查关键字段的 PodSecurity 判定器（baseline / restricted 两档）；`production/verify.sh` 是生产版，在 kind v1.31.0 上给命名空间打 PSA 标签、提交 privileged / restricted Pod，并搭一个带 htpasswd 认证的本地 registry，实跑 `imagePullSecrets` 的无凭据 / 正确凭据 / 错误凭据 / 缺失凭据四条路径。

## 跑法

原理版：

```bash
cd tools/examples/7.22-pod-security
go run main.go
```

生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2，新建 kind 集群 `luban722` 与 registry 容器，结束时清理）：

```bash
KIND=/opt/luban720/kind KUBECTL=/opt/luban720/kubectl sh production/verify.sh
```

## 真实输出

见 [raw.txt](raw.txt)。要点：

- 原理版：`privileged-pod [baseline] DENY (1)`，`plain-pod [baseline] ALLOW`，`restricted-bad [restricted] DENY (4)`，`restricted-good [restricted] ALLOW`。
- 命名空间 `enforce=baseline` 时，带 `privileged: true` 的 Pod 被拒：`violates PodSecurity "baseline:latest": privileged (container "app" must not set securityContext.privileged=true)`。
- `enforce=baseline + warn=restricted` 时，普通 Pod 创建成功但打印 `Warning: would violate PodSecurity "restricted:latest": ...` 四条；把命名空间改成 `enforce=restricted` 时，kubectl 还会点名已有的 `plain-pod` 违规。
- `enforce=restricted` 时，没有 securityContext 的 Pod 被拒，错误里四条原因：`allowPrivilegeEscalation != false`、`unrestricted capabilities`、`runAsNonRoot != true`、`seccompProfile`。
- 补齐 `runAsNonRoot/runAsUser/seccompProfile/allowPrivilegeEscalation/readOnlyRootFilesystem/capabilities.drop` 后 Pod 运行；`exec id` 为 `uid=10001 gid=0(root)`；`touch /tmp/x` 报 `Read-only file system`，挂 `emptyDir` 到 `/tmp` 后写入成功。
- 失败路径：`runAsNonRoot: true` 但镜像默认以 root 跑，Pod 停在 `CreateContainerConfigError`，事件为 `Error: container has runAsNonRoot and image will run as root`。
- 私仓：本地 `registry:2.8.3` 带 htpasswd 认证，无凭据 `curl /v2/` 返回 `401 Unauthorized`；Pod 不带 `imagePullSecrets` 停在 `ErrImagePull`，事件为 `no basic auth credentials` / `ImagePullBackOff`；`kubectl create secret docker-registry` 建出 `kubernetes.io/dockerconfigjson` 类型 Secret，带上后 `Running`；密码错（新 tag `2.0`）报 `401 Unauthorized`；`imagePullSecrets` 指向不存在的 Secret 时先出现 `FailedToRetrieveImagePullSecret`，随后同样是 `no basic auth credentials` / `ImagePullBackOff`。

## 浮动说明

- `pull-bad-secret` 与 `pull-missing-secret` 第一次测试时因节点已缓存 `:1.0` 镜像而直接 Running；随后改用新 tag `:2.0` / `:3.0` 重测，才拿到真实拉取失败回显（见 `raw.txt`）。自己复现时若复用同一 tag，注意 `imagePullPolicy` 默认是 `IfNotPresent`。
- kind 节点访问 HTTP 的本地 registry 需要在 kind 配置里写 `containerdConfigPatches`（见 `production/verify.sh`）；生产里一般用 HTTPS + CA，不要照搬 HTTP mirror。
- 密码是演示用的 `demo / Luban720pass`，仅存在于一次性实验容器里。
- 本次实测的 `uid=10001 gid=0(root)` 是因为 `runAsGroup` 未写（镜像里 GID 0），若要求组也非 0，需补 `runAsGroup`。
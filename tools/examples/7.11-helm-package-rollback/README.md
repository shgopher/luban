# 7.11 包管理与 Helm：示例区

对应正文：[7.11 包管理与 Helm](../../v2/L0-运行时底座/7-容器编排/7.11-包管理与Helm.md)。

## 原理版：`principle/`

纯 Go，无第三方依赖；只算账，不连集群。

```bash
cd tools/examples/7.11-helm-package-rollback/principle
go run .          # 或远程：/usr/local/go/bin/go run .
go vet ./...
```

四笔账：values 覆盖与拼错 key、schema 类型拒绝、release r1→r2→r3 与回滚后清单、回滚不碰 PVC/CRD、Kustomize 结构补丁。本机 darwin/go1.27.1 与远程 Ubuntu/go1.24.5 输出逐字一致，sha1 `b6042c8c1c15952805e0ab418be72bfdfef66e62`，原始回显在 `raw/local-principle.txt` / `raw/remote-principle.txt`。

## 生产版：`production/`

真实 Helm v3.16.4 + kind v0.26.0 + Kubernetes v1.31.0 + Docker 29.10.2，远程 Ubuntu 24.04.1 / 内核 6.8.0-48-generic。

前置：远程已有 kind 集群 `d78` 与 kubeconfig `/root/.kube/config`；节点已缓存 `docker.io/library/nginx:alpine` 与 `docker.io/library/busybox:1.36`；工具在 `/root/luban711-verify-20261215/bin/`（helm 由 get.helm.sh 官方 tgz 解包，kubectl/kind 从既有目录复制）。

```bash
scp -r production root@<host>:/root/luban711-verify-20261215/
ssh root@<host> 'bash /root/luban711-verify-20261215/production/run.sh'
```

脚本只新建命名空间 `helm711c`，全量真实回显 `raw/remote-production.txt`（104 行，sha1 `30ae190210c222e07ce37bd3ac4fe29214cfc22b`），其中末尾的 `helm lint` 是补跑后追加并同步到远端回显文件的。三条失败路径的原始 stderr 分别在 `raw/bad-type.log`、`raw/bad-key.log`、`raw/wait-fail.log`。

实测关键数字（与正文、原理版三处一致）：

- `helm template` 默认 `replicas=1 image=nginx:alpine`，加 `values-prod.yaml` 后 `replicas=3 image=busybox:1.36`；
- schema 两类拒绝：`Invalid type. Expected: integer, given: string` 与 `Additional property replicasCount is not allowed`，两次 rc=1；
- install r1 / upgrade r2 / rollback r3，`helm history` 三条；回滚后 `replicas=1 image=nginx:alpine`；
- PVC UID 回滚前后均为 `68cf78fd-b33a-46ec-b431-3d2cc06c7dbf`，uninstall 后仍在；CRD `widgets.example.com` uninstall 后仍在；release Secret 三个版本；
- `--wait` 失败路径 rc=1，报错 `context deadline exceeded`，Pod 状态 `ErrImagePull` + `nginx:9.9.9-missing: not found`；
- `lookup`：`helm template` 渲染 `OFFLINE-NONE`，在线安装后 ConfigMap 里是 `ONLINE-FOUND`；
- Kustomize：base 1 个容器，overlay 加 sidecar 后 2 个容器。

## 浮动说明与边界

- 时间戳、Pod 随机后缀、PVC UID 会随环境变化；正文只引用本次真实回显中的值，复跑时以回显为准。
- 本次只为镜像加标签/确认缓存，未从公网拉镜像；换环境时若节点没有 nginx/busybox，需要先预置镜像。
- 脚本**不删除**远程既有容器、镜像、命名空间或 release；末尾只打印回滚命令与本次写入范围。
- 多架构 `docker save` 会让 `kind load` 报 `content digest ... not found`；这里改用节点内已缓存镜像，绕开该坑。

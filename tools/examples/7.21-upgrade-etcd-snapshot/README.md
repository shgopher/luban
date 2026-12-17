# 7.21 集群升级与 etcd 备份恢复

对应：[7.21 集群升级与 etcd 备份恢复：版本偏差、kubeadm upgrade、快照恢复](../../../v2/L0-运行时底座/7-容器编排/7.21-集群升级与etcd备份恢复.md)

本目录给出两层演示：`main.go` 是不依赖集群的原理版，用最小 KV + 修订号 + 快照演示“快照只回到拍摄那一刻，之后的写入会丢”；`production/verify.sh` 是生产版，在 kind v1.31.0 上跑一次 `kubeadm upgrade plan → apply v1.31.14 → 升级 kubelet → drain/uncordon`，并在真实 etcd 上跑 `snapshot save → status → restore`。

## 跑法

原理版：

```bash
cd tools/examples/7.21-upgrade-etcd-snapshot
go run main.go
```

生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2，新建 kind 集群 `luban721` 与 etcd 容器，结束时清理）：

```bash
KIND=/opt/luban720/kind KUBECTL=/opt/luban720/kubectl sh production/verify.sh
```

## 真实输出

见 [raw.txt](raw.txt)。要点：

- 原理版：rev 1 写 `/demo/key=v4` 后拍快照；rev 2/3 写入 `after-snapshot` 与 `newkey=新增`；RESTORE 后 `key=v4`、`newkey=""`。
- 真实 kind 集群 `kubeadm upgrade plan`：当前 1.31.0，目标 v1.31.14，明确提示 “Before you can perform this upgrade, you have to update kubeadm to v1.31.14”。
- 失败路径：kubeadm 还是 v1.31.0 就 `kubeadm upgrade apply v1.31.14`，FATAL：`Specified version to upgrade to "v1.31.14" is higher than the kubeadm version "v1.31.0"`。
- 把 kubeadm 换成 v1.31.14 后 apply 成功：etcd / kube-apiserver / kube-controller-manager / kube-scheduler 逐项 `upgraded successfully`，`[upgrade/successful] SUCCESS!`；控制面镜像变为 v1.31.14（etcd 镜像升到 `3.5.24-0`），`kubeadm-config` 的 `kubernetesVersion` 变为 `v1.31.14`；旧清单备份在 `/etc/kubernetes/tmp/kubeadm-backup-manifests-2026-12-17-14-09-11/`。
- 升级后节点仍显示 `v1.31.0`（kubelet 还没升）；替换 kubelet 二进制并重启 kubelet 后，`kubectl get nodes` 显示 `v1.31.14`。
- `kubectl drain --ignore-daemonsets --delete-emptydir-data`：节点变成 `Ready,SchedulingDisabled`，`drained`；`uncordon` 后恢复。失败路径：节点上有裸 Pod `bare-sleeper` 时 drain 报 `cannot delete Pods that declare no controller (use --force to override)`。
- etcd 快照：`snapshot save` 多个 endpoints 会报 `snapshot must be requested to one selected node, not multiple`，必须只给一个端点；`snapshot status` 显示 revision 4 / 11 keys / 20 kB（3.5.17 提示改用 `etcdutl`）。
- 快照后写入 `after-snapshot` 与 `newkey`，restore 到新目录并起单成员 etcd 后：`/demo/key` 回到 `v4`，`/demo/newkey` 为空（`get` 无输出）。
- 失败路径：对非空目录重复 restore 报 `Error: data-dir "/backup/restore" not empty or could not be read`。
- 真实 kubeadm 集群快照：kind v1.31.0，etcdctl v3.5.15，快照 1.3 MB / revision 805 / 814 keys；restore 后能查到 `/registry/configmaps/default/snap-demo`（快照前创建的 ConfigMap），共恢复出 334 个 `/registry/` 前缀键。

## 浮动说明

- `SNAPSHOT` / `RESTORE` 的 revision、key 数量随集群里对象变化；`raw.txt` 保留 2026-12-17 当次回显。
- 版本号 `v1.31.14` 是 2026-12-17 时 v1.31 系列的最新 patch；读者按自己集群运行 `kubeadm upgrade plan` 时给出的目标版本替换。
- kind 集群里没有包管理器升级 kubelet 的流程，本次用“替换 `/usr/bin/kubelet` 二进制并重启 kubelet”模拟真实的包升级步骤；生产上用发行版包管理器升级 kubelet，`kubeadm upgrade apply` 之后同样需要重新启动 kubelet。
- 多控制面集群的逐台 `kubeadm upgrade node` 与 etcd 增量备份（如 `--snapshot` 周期备份、Velero）未在本次环境实测，正文按边界写明。
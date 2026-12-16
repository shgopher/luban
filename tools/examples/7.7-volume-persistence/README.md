# 7.7 存储卷与持久化 · 两层演示

对应正文：[7.7 存储卷与持久化](../../../../v2/L0-运行时底座/7-容器编排/7.7-存储卷与持久化.md)

## 原理版：40 行 Go 走三笔账

跑法：

```bash
cd principle
go run .
go vet ./...
```

真实输出（本机 Go 1.27.1/darwin 与远程 Ubuntu 24.04.1/Go 1.24.5/linux 逐字一致，sha1 `29c399d632a4ec607ec85787ceebe53f493cad36`，保存在 `raw/principle.txt`）：

```text
账1 绑定：请求 2Gi/standard/RWO → pv-b（volumeName 是结果，不是输入）
账2 名字：模板 data + 名字 web + 序号 0 = data-web-0
账2 重建：emptyDir=gone，data-web-0=marker
账3 删 PVC（Delete）：底层盘=gone
账3 删 PVC（Retain）：底层盘=disk-77（Released，等人回收）
```

这三笔账对应正文的手算：容量 ≥ 请求、访问模式与类名相同才撮合；StatefulSet 的 PVC 名由模板名 + 名字 + 序号拼出；`reclaimPolicy` 决定删 PVC 后底层盘的命运。程序不连集群，去掉 K8s 也能独立跑。

## 生产版：远程 Ubuntu + Docker + kind 真集群

环境：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / kind v0.26.0 / `kindest/node:v1.31.0` / kubectl v1.31.0。远程自建目录 `/root/luban77-verify-20261215/`，kind / kubectl 二进制放在该目录的 `bin/`，不写环境变量到系统配置。

跑法（远程）：

```bash
# 一次性：把 kind、kubectl、production/、manifests/ 放进自建目录后
LUBAN77_ROOT=/root/luban77-verify-20261215 ./production/run.sh
```

脚本只创建/删除自建集群 `d77` 与命名空间 `l77-demo`；结束时执行 `kind delete cluster --name d77`，不碰远程既有对象。完整 139 行真实回显在 `raw/remote-production.txt`（sha1 `2b2fa5ee30c0eb7102a3d93368ba76dc6852b185`）。关键判据：

```text
standard   rancher.io/local-path   WaitForFirstConsumer   Delete

FAIL-1: Warning  ProvisioningFailed  storageclass.storage.k8s.io "no-such-sc" not found
ROLLBACK-1: pvc-bad   Bound    pvc-2998d5b4-4c97-4748-a8dd-7aee1cff031a   1Gi   RWO   standard
DC-1: WRITE_OK / luban77-marker / luban77-cache → AFTER_RECREATE / luban77-marker / CACHE_GONE
DC-2: web-0 → web-0；缩容后 data-web-0 与 data-web-1 都仍 Bound；扩回后 web-1
DC-3: pvc-d50707f9-…   keep   Retain   Released；宿主目录里 retain-marker 仍在
DC-4: PV_GONE pvc-good
FAIL-2: patch rc=1；only dynamically provisioned pvc can be resized and the storageclass that provisions the pvc must support resize
CLEAN: namespace/storageclass 删除，d77 删除，最后 No kind clusters found.
```

两条失败路径分别是「storageClassName 写错导致 PVC Pending」与「StorageClass 没开 `allowVolumeExpansion` 导致扩容被 Forbidden 拒绝」；两条都有修法：改成存在的类名并给 PVC 建消费者 Pod，或在 SC 上显式打开扩容开关。可退命令写在脚本末尾，触发条件是实验结束或卷绑定卡住要重来。

浮动说明：PV 名字里的 UUID、Age、时间戳随每次创建变化，不复现逐字值；状态码、事件原因、Released/PV_GONE、marker 是否存在这些判据稳定。`hostPath` 的 `drwxrwxrwx` 是 kind 的 local-path provisioner 默认权限，不要照搬到生产。

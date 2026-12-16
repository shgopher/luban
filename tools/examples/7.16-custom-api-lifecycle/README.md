# 7.16 自定义 API 的完整生命周期

对应：[7.16 自定义 API 的完整生命周期](../../../v2/L0-运行时底座/7-容器编排/7.16-自定义API的完整生命周期.md)

两层演示共用同一条链：① types → ② 生成 → ③ 准入 → ④ 注册 → ⑤ 控制器 → ⑥ 对账。`principle/main.go` 用纯 Go 把六环各缩成一个函数，回答「它怎么动」；`production/` 在真实 kind 集群里造一个 CRD，回答「上线后命令长什么样、错在哪一环」。

环境：远程 Ubuntu 24.04.1（内核 6.8.0-48-generic），Docker 29.10.2，kind 集群 `d78`（控制面容器 `d78-control-plane`，K8s v1.31.0，节点镜像 `kindest/node:v1.31.0`）。原理版在远程 Docker `golang:1.24-alpine`（容器内 go1.24.13）跑；本地 go1.27 复跑输出逐字一致。控制器与 cleaner 是验证程序，在远程主机用 go1.24.5 运行，通过 `docker exec <控制面> kubectl` 操作真实 apiserver；真实控制器生产代码用 client-go/informer，本节不依赖外部 Go 模块。

## 跑法

```bash
# 1 原理版：远程 Docker
scp principle/main.go root@<远程机>:/root/luban716-verify-20261215/principle/main.go
ssh root@<远程机> \
  'docker run --rm -e GOMAXPROCS=1 \
   -v /root/luban716-verify-20261215/principle:/src -w /src \
   golang:1.24-alpine go run main.go'

# 2 生产版：复用远程已有 kind 集群，只新建 luban716 命名空间、minersets CRD
#    与两条 ValidatingAdmissionPolicy 对象
scp production/* root@<远程机>:/root/luban716-verify-20261215/production/
ssh root@<远程机> 'bash /root/luban716-verify-20261215/production/verify.sh'
```

`verify.sh` 故意先应用缺 `/status` 的 CRD，再应用带子资源的版本；故意创建 `replicas: 6` 的非法对象。脚本可重复执行：只改动自己建的 `luban716` 命名空间与 `minersets.apps.luban716.dev`，不碰远程既有容器、镜像或对象。

## 真实输出

- [principle-raw.txt](principle-raw.txt)：九行确定性输出。`admit` 补出 `displayName=miner-for-ms-1`；调谐前 `gen=1 observed=0 ready=0`，调谐后 `gen=1 observed=1 ready=3`；deepcopy 副本 `ready=0` 而原对象仍 `ready=3`；cleaner 把 DB 残留从 `true` 变 `false`；删除保护开时拒绝、关后 `<nil>`。
- [production-raw.txt](production-raw.txt)：K8s v1.31.0 全套回显。关键点：
  - `spec.replicas` 不写时由 schema 默认成 `2`（`ms-default`）；写 `6` 被拒：`spec.replicas in body should be less than or equal to 5`。
  - 缺 `/status` 时 API 资源列表只有 `minersets`，patch 子资源回 `NotFound`，而对象 `kubectl get` 仍在；补上后列表出现 `minersets/status`，patch 回 `patched`，`generation/status.observed/status.ready = 1 1 3`。
  - ValidatingAdmissionPolicy 拒绝受保护对象：`denied request: deletion protection is on`；去掉注解后删除成功：`"ms-1" deleted`。
  - Go 控制器读到 `generation=1 observedGeneration=0` → PATCH `/status` → `status: 1 3`。
  - DB 残留文件从 `ms-1,pending,2026-12-15` 被 cleaner 清成空字符串。

## 可退命令（本次未执行）

```bash
docker exec d78-control-plane kubectl delete -f /root/luban716-verify-20261215/production/admission.yaml
docker exec d78-control-plane kubectl delete ns luban716
docker exec d78-control-plane kubectl delete crd minersets.apps.luban716.dev
```

## 浮动说明与验证边界

- `date`、Pod UID、集群资源版本每次运行会变；判据是字段名、`generation`/`observedGeneration` 数值与报错文本，不是时间戳。
- CRD 路线用 OpenAPI schema 默认值与 CEL 校验代替 onex 的内置 admission 插件；aggregated apiserver 路线的 `code-generator` 全套生成物与 `pkg/apis/apps/` 目录结构**未在本环境生成**，缺的是 onex 仓库与固定版本的 code-generator 工具链，正文已把这部分标为源码口径。
- `DB` 用远程主机上的残留文本文件代替，没有起 MySQL；缺的是 MySQL 镜像与 onex 的 `store.IStore` 实现。对账的判断逻辑（先查 K8s、再删第二存储）与生产一致，但不是真实 SQL。
- 控制器验证程序用 `kubectl` 子进程访问 apiserver，便于零依赖复现「读 generation → 写 /status」；真实生产控制器用 `controller-runtime` 与 informer 缓存，见正文对 7.19 的引用。
- **没有删除远程任何既有内容。** 本次新建并保留：`luban716` 命名空间、`minersets.apps.luban716.dev` CRD、`luban716-deletion-protection` 策略与绑定、`ms-default` 对象、远程 `/root/luban716-verify-20261215/` 目录与残留文件；`ms-1` 是为验证 cleaner 而由本脚本自己创建并删除的。需要清理时按上面的可退命令执行。

# 7.10 Operator 与 CRD 可复跑示例

两层演示并列重要：

- **原理版 `principle/`**：纯 Go、零第三方依赖，固定输入走一遍五笔账（创建 → 调谐 → 外部改动 → 用户改 spec → finalizer 失败/成功 → 准入拒绝）。本机 darwin/go1.27.1 与远程 Ubuntu/go1.24.5 输出逐字一致。
- **生产版 `production/`**：远程 Ubuntu 24.04 + Docker 29.10.2 + kind v1.31.0 真集群 `d78`。自建 CRD `databases.example.com`、最小控制器、ValidatingAdmissionPolicy、RBAC；验证 schema 拒绝、status 子资源、ownerReferences 级联、finalizer 卡住与解除、准入拒绝、can-i 权限边界。

## 复跑步骤

本机原理版：

```bash
cd tools/examples/7.10-operator-crd/principle
go vet ./... && go run . | tee ../raw/local-principle.txt
```

远程生产版（集群需预先存在，脚本只创建自有对象）：

```bash
# 本机：上传
rsync -av -e 'ssh -o BatchMode=yes' tools/examples/7.10-operator-crd/ \
  root@189.24.91.75:/root/luban710-verify-20261215/
scp -o BatchMode=yes /tmp/l710-controller-linux \
  root@189.24.91.75:/root/luban710-verify-20261215/bin/l710-controller

# 远程：跑
ssh -o BatchMode=yes root@189.24.91.75 \
  'cd /root/luban710-verify-20261215/production && bash run.sh > ../raw/remote-production.txt 2>&1'
ssh -o BatchMode=yes root@189.24.91.75 \
  'cat /root/luban710-verify-20261215/raw/remote-production.txt'
```

控制器刻意用 `kubectl` 子进程而不是 client-go：零依赖、100 行内可读，API 调用仍真实发生。生产系统请用 controller-runtime 的 informer + workqueue，理由见正文「Etcd Operator 的真实取舍」。

## 回显文件

- `raw/local-principle.txt`：本机 go run 原始输出。
- `raw/remote-principle.txt`：远程 go run 原始输出，与本机逐字一致。
- `raw/remote-production.txt`：远程 kind 集群完整回显（含真实 UID、错误文本、控制器日志）。

## 回滚与边界

生产脚本不删除任何既有对象；只创建命名空间 `l710-op`、CRD、VAP/Binding、SA/Role/RoleBinding 与其中的 Database/ConfigMap。重跑会 `apply` 覆盖自有对象。若自建 finalizer 对象卡在 Terminating，先把它注解改成 `luban.io/cleanup=ok`，或手工摘掉 `luban.io/cleanup`；不要修改其他人创建的 finalizer。

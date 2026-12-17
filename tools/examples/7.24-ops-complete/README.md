# 7.24 生产运维补全：Gateway API、临时调试容器、cordon 与 drain、API 审计日志

对应：[7.24 生产运维补全：Gateway API、临时调试容器、cordon 与 drain、API 审计日志](../../../v2/L0-运行时底座/7-容器编排/7.24-生产运维补全-GatewayAPI-临时容器-cordon与drain-审计日志.md)

本目录给两层演示：`main.go` 是不依赖集群的原理版，用 Go 演示 Gateway API 的 host+path（最长前缀优先）选后端、以及审计策略「第一条命中规则说话」在不同规则顺序下把 Secret 操作判成 RequestResponse 还是 Metadata；`production/verify.sh` 是生产版，在开了 kube-apiserver 审计日志的 kind v1.31.0 上装 Gateway API CRD v1.2.1 与 NGINX Gateway Fabric 2.9.2，实跑 Gateway/HTTPRoute 成功与 404/BackendNotFound 失败路径、`kubectl debug` 临时容器、`cordon`/`drain`/PDB 阻断，以及审计日志把 Secret base64 写进 `requestObject.data` 的实测。

## 跑法

原理版：

```bash
cd tools/examples/7.24-ops-complete
go run main.go
```

生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2，新建 kind 集群 `luban724-ops`，结束时清理）：

```bash
KIND=/opt/luban723/kind KUBECTL=/opt/luban723/kubectl sh production/verify.sh
```

## 真实输出

见 [raw.txt](raw.txt)。要点：

- 原理版：`Host=demo.luban.local Path=/api/orders -> api:8080 (命中 HTTPRoute api-route)`（最长前缀优先），`Host=other.luban.local Path=/ -> 404`；`create secrets` 旧策略 `RequestResponse`、修后 `Metadata`。
- Gateway API：GatewayClass `nginx` `ACCEPTED True`；`Gateway demo-gw` `PROGRAMMED True ADDRESS 10.96.10.15`；`HTTPRoute web-route` `Accepted=True ResolvedRefs=True`；NGF 在 `gw-demo` 建出的 `demo-gw-nginx` 是 `NodePort 80:31942/TCP`。带 `Host: demo.luban.local` 请求节点 IP 端口返回 `hello from Gateway API`；Host 不匹配直接返回 nginx 404；`broken-route` 指向不存在的 `missing-svc` 时 `ResolvedRefs=False(BackendNotFound)`，消息 `spec.rules[0].backendRefs[0].name: Not found: "missing-svc"`。
- 临时调试容器：`--target=nope` 报 `spec.ephemeralContainers[0].targetContainerName: Not found: "nope"`；`--target=web --container=debugger` 后 `logs -c debugger` 输出 `from-ephemeral`、`hello from Gateway API`，状态 `exit=0 reason=Completed`，Pod 的 `spec.ephemeralContainers` 里能看到 `debugger target=web`。
- cordon/drain：cordon 后节点 `Ready,SchedulingDisabled`，新 Pod Pending 事件 `1 node(s) were unschedulable`；裸 Pod 阻断 drain 报 `Pods that declare no controller (use --force to override)`；PDB `minAvailable: 1` 保护单副本 web 时，即使加 `--force` 也报 `Cannot evict pod as it would violate the pod's disruption budget.`；删 PDB 后 drain 成功，`uncordon` 恢复。
- API 审计日志：`/var/log/kubernetes/audit.log` 7005 行；get configmap 记 `level: Metadata`；把 secrets 设成 RequestResponse 后，create secret 的 `requestObject.data.password` 是 `c3VwZXItc2VjcmV0LWRlbW8=`，base64 解码就是 `super-secret-demo`——Secret 只做了 base64 编码，不是加密。

## 浮动说明

- NGF 2.9.2 的 `deploy/nodeport/deploy.yaml` 不含 Gateway API 标准 CRD，也不含 NGF 自己的 `deploy/crds.yaml`；两者都要先 `kubectl apply --server-side`，否则报 `no matches for kind "GatewayClass" / "NginxProxy"`。
- NGF 自动创建的 NodePort（本次 31942）是随机的，脚本用 `kubectl get svc ... -o jsonpath` 现取；单节点 kind 下从宿主机访问要打节点容器 IP（本次 172.22.0.2），不能打 127.0.0.1。
- 测试时 PDB 阻断 drain 的 `Cannot evict pod ...` 是在 `--timeout=15s` 内重试时打印的；实际终端输出可能在 `--timeout` 末尾同时报 `global timeout reached`。
- 审计日志里的访问时间、用户、Pod 名（ReplicaSet 哈希）每次会变；`level`、`verb`、`data` 的 base64 是本次实测值。

# 20.3 分布式互斥：Ricart-Agrawala 示例区

对应正文：[20.3 分布式互斥](../../../v2/L1-分布式原理/20-分布式互斥/20.3-分布式互斥.md)。

两层演示：原理版纯 Go 把全序、全票、消息数、多数派写成可复跑的整数账；生产版用真 etcd 3.5.16 把「全部票键为空才放行」当成全票互斥，验证零容错与多数派降级。

## 原理版

```bash
cd principle && go vet ./... && go run .
```

纯 Go，无外部依赖，时间用整数模拟，输出确定。五笔账：全序裁决、同时间戳比编号、全票进入、单节点不可达卡住、多数派门槛。

## 生产版

前置：Docker 可用，镜像 `quay.io/coreos/etcd:v3.5.16`（缺镜像时脚本打印拉取命令，不自动联网）。固定容器名 `luban203-etcd`，键在 `/luban203/<时间戳>/` 下；同名容器复用，不删除任何既有对象。

```bash
bash production/run.sh
```

五个场景：全票 txn 成功、票键被占导致全票失败、多数派（3/5）成功而全票（5/5）失败、租约到期自动放票、失败路径与只读回退。

## 真实回显

- `raw/local-principle.txt`：本机 Go 1.27.1 / darwin
- `raw/remote-principle.txt`：远程 Go 1.24.5 / linux，与本机逐字一致
- `raw/local-production.txt`：本机 Docker 29.9.2 / etcd 3.5.16
- `raw/remote-production.txt`：远程 Docker 29.10.2 / etcd 3.5.16，判据行与本机一致

## 浮动说明

租约 ID、命名空间时间戳、`took = …` 耗时每次运行都不同，不作为判据；判据是 SUCCESS/FAILURE、`true/false`、退出码与 `already expired` 这些结论行。

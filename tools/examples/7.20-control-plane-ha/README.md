# 7.20 控制面高可用：etcd quorum 与多副本

对应：[7.20 控制面高可用：etcd quorum 与多副本](../../../v2/L0-运行时底座/7-容器编排/7.20-控制面高可用-etcd-quorum与多副本.md)

本目录给出两层演示：`main.go` 是不依赖集群的原理版，按成员数与存活数计算 quorum，并模拟网络分区下每一侧还能不能读写；`production/verify.sh` 是生产版，在 Docker 里起一个三成员 etcd（v3.5.17），依次停一台、停两台、再恢复，观察写入与健康检查的真实表现。

## 跑法

原理版（本机 Go，或任意有 Go 的容器）：

```bash
cd tools/examples/7.20-control-plane-ha
go run main.go
```

生产版（远程 Ubuntu 24.04.1 / Docker 29.10.2，镜像 `quay.io/coreos/etcd:v3.5.17`，容器跑完即删）：

```bash
sh production/verify.sh
```

## 真实输出

见 [raw.txt](raw.txt)。要点：

- 原理版输出：3 成员 quorum=2、容忍坏 1；5 成员 quorum=3、容忍坏 2；4 成员 quorum=3，和 3 成员一样只容忍坏 1，多花一台不涨容错；5 台分成 2+2+1 时三侧都拒绝。
- 生产版三成员全活时 `member list` 三行 `started`，`put /demo/key v1` 返回 `OK`。
- 停 etcd3 一台后：`put v2` 成功（客户端会打印几条指向已停节点的 `DeadlineExceeded` 警告），`get` 能读到 `v2`。
- 再停 etcd2（只剩 1/3）：`put` 与 `get` 都返回 `Error: context deadline exceeded`，`endpoint health` 三行 `unhealthy`、`Error: unhealthy cluster`。
- 重新启动 etcd3（2/3 存活）：`put v4` 返回 `OK`，`get` 读到 `v4`；再起 etcd2，三个端点恢复 `healthy`。

## 浮动说明

- 健康检查的耗时（`took = 19.489268ms` 等）每次不同；`raw.txt` 保留 2026-12-17 当次回显。
- 停 etcd3 后客户端会打印 2 条重试警告（指向被停节点的 `DeadlineExceeded`），这是客户端轮询多个端点时的现象，不影响本次 `OK` 的结果。
- 本次只演示 etcd 成员投票这一层；多控制面 / `--control-plane-endpoint` 的完整搭建（3 台 master + LB）受机器资源限制未实测，正文明确标为“配置写法，不是实测”。
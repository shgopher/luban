# 21.10 Bully 与多数派选主：示例区

对应正文：[21.10 Bully 与多数派选主](../../../../v2/L1-分布式原理/21-共识与选主/21.10-Bully与多数派选主.md)。

本目录分两层：

- `principle/`：纯 Go 程序，验证 Bully 的“最大者当选”“同时发起消息量 n(n-1)/2”“分区双主”和多数派门槛/相交；不需要 Redis、Kafka、etcd。
- `production/`：真实 etcd 3.5.16 三节点集群，验证稳态恰好一个 leader、少数派写入失败、恢复多数派后可退。

## 跑法

本机 Go 1.27.1 / Docker 29.9.2：

```bash
cd tools/examples/21.10-bully-quorum/principle
go run .

cd ../production
bash run.sh
```

生产版需要 Docker 与本地镜像 `quay.io/coreos/etcd:v3.5.16`。脚本只创建以 `luban2110-` 开头的容器与网络；遇到同名对象会跳过，不删除任何既有对象。脚本运行后保留容器与数据，便于复核；如需清理，先确认这些对象确由本脚本创建，再自行停止或删除。

## 真实回显

- `raw/local-principle.txt`：本机 Go 1.27.1 输出。
- `raw/local-production.txt`：本机 etcd 3.5.16 输出。
- `raw/remote-principle.txt`、`raw/remote-production.txt`：远程 Go 1.24.5 / Docker 29.10.2 输出。

原理版输出稳定，无随机数与时间戳。生产版输出中的节点 ID、term、时间戳可能变化；判据是“恰好一个 leader”“少数派写入退出码 1”“重启后可读写”，不是逐字相等。

## 常见失败

| 现象 | 原因 | 处理 |
|---|---|---|
| 原理版提示找不到模块 | 不在 `principle/` 目录，或 Go 版本过低 | 进入该目录后执行，Go ≥ 1.21 |
| 生产版提示缺少镜像 | 本地没有钉死版本 | `docker pull --platform linux/amd64 quay.io/coreos/etcd:v3.5.16` |
| 少数派写入返回 `context deadline exceeded` | 预期行为：只剩 1/3，凑不齐 2 票 | 重启另外两台，不要强制单节点写 |

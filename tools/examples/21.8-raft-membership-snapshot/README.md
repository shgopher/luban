# 21.8 成员变更与快照：可复跑证据

对应正文：[21.8 Raft：成员变更与快照](../../../v2/L1-分布式原理/21-共识与选主/21.8-Raft成员变更与快照.md)

## 原理版（本机 Go，无外部依赖）

```bash
cd principle/quorum && go run main.go
cd ../snapshot && go run main.go
```

真实回显：`raw/principle-quorum-2026-12-13.txt`、`raw/principle-snapshot-2026-12-13.txt`。

- quorum：枚举旧/新配置的所有多数派，找交集为空的反例；3→4、4→5 必相交，3→5、5→7 有反例。
- snapshot：快照覆盖到 `(index=100, term=2)`，follower 的 `next` 与 `term` 决定补日志还是发快照。

两份程序都只用 Go 标准库，输出会随枚举顺序固定，不随机器变化。

## 生产版（远程 Docker，etcd 3.5.16）

镜像钉死为 `quay.io/coreos/etcd:v3.5.16`；远程 Docker 29.10.2；网络 `luban218-net`。

```bash
# 在能访问该 Docker daemon 的机器上执行；重跑请换 PREFIX，实验容器保留不删
PREFIX=luban218 bash production/run-remote.sh | tee raw/remote-etcd-$(date +%F).txt
```

`raw/remote-etcd-2026-12-13.txt` 是本次真实回显，关键结论：

1. 三节点起步，`member list` 3 个成员，写入 `order/218=paid-99`。
2. `member add` 加第 4 个节点，启动后成员表 4 个；健康后加第 5 个，成员表 5 个且 `endpoint health` 全 true。
3. 失败路径一：刚加完第 4 个就立刻加第 5 个，回显 `etcdserver: unhealthy cluster`（等健康后重试成功）。
4. 失败路径二：重复 peer URL 被拒 `Peer URLs already exists`，成员数不变。
5. 拍快照前 `order/218=paid-99`，`snapshot status` 给 `HASH=b6053698 REVISION=7 TOTAL KEYS=16`；主节点 `RAFT TERM=2`、`RAFT INDEX=37`。
6. 快照后写入 `paid-188`；用快照恢复到**新空目录**并启动 `restored5`，读回 `paid-99`，主集群仍是 `paid-188`。
7. 失败路径三（可退）：恢复到已有目录报 `data-dir "/restore/node1" not empty or could not be read`，换空目录重试退出码 0。

## 口径说明

- etcd 的 `revision` 是键值存储的修订号，不是 Raft 快照里的 `lastIncludedIndex`；etcd 不直接暴露 `lastIncludedTerm`，正文用 `RAFT TERM/INDEX` 对照说明，不把两者混为一谈。
- 联合共识是 etcd/raft 库的能力；etcd 应用层（`etcdctl member add/remove`）仍要求一次一个节点，所以生产版演示逐个变更，原理版演示双多数派。
- 远程只创建容器、目录、网络与快照，未删除任何既有对象；重跑务必换 `PREFIX`，避免同名冲突。

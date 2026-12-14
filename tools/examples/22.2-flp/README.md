# 22.2 FLP 不可能性：配套代码

对应正文：[22.2 FLP 不可能性](../../../v2/L1-分布式原理/22-故障模型与理论边界/22.2-FLP不可能性.md)

两层演示：

- `principle/`：纯 Go，无网络、无第三方依赖。把两台机器、一条在途消息写成确定规则，跑出「同一本地视图，崩溃扩展得 0、送达扩展得 1」的二价状态。
- `production/`：真实 MySQL 8.0.46。用 300ms 租约（部分同步假设）+ epoch fencing token 演示工程上怎样换掉 FLP 的前提，并给出四组真实回显与失败路径。

## 原理版

```bash
cd principle
go run .
```

真实回显：`raw/local-principle-2026-12-13.txt`、`raw/remote-principle-2026-12-13.txt`（两端逐字一致）。

```text
S = {A 提议 0，B 提议 1，B→A 消息 1 在途，A.inbox=[]}
A 本地视图 → proposal=0 inbox=[]
扩展一 B 崩溃：A 决定 0，B 不决定
扩展二 B 未崩溃：A 收到 1 后决定 1，B 决定 1
...
结论：要终止就得在视图相同处决定；要一致就不能决定。异步 + 崩溃 + 确定性 → 无法两全。
```

## 生产版

前置：本机或远程有 MySQL 8.0.46，能连到 `127.0.0.1:13371`，库 `lab222`。DSN 通过环境变量 `FLP_DSN` 注入，口令不写进源码或回显。

```bash
cd production
go build -o flp222-prod .
export FLP_DSN='root:<口令>@tcp(127.0.0.1:13371)/lab222?parseTime=true'

./flp222-prod -seed                         # 建表并复位到 epoch=0
./flp222-prod -holder A -value 1            # A 拿租约，写决定 1
./flp222-prod -holder B -value 0            # 300ms 内 B 放弃，rc=4
./flp222-prod -holder B -value 0 -wait-ms 400  # 等过租约，B 换主写决定 0，epoch=2
./flp222-prod -holder A -value 1 -stale-epoch 1 # 旧 A 的 epoch=1 被 fencing 挡住，rc=3
./flp222-prod -dry-run                      # 只打印计划，不连库不写库
```

真实回显：`raw/local-production-2026-12-13.txt`、`raw/remote-production-2026-12-13.txt`。除了错误行里的客户端 IP（本机 `192.168.65.1`、远程 `172.17.0.1`），两端逐字一致；关键四行：

```text
换主成功：holder=A epoch=1 value=1 lease=300ms（部分同步假设生效）
租约仍有效：holder=A epoch=1（300ms 租约未到）→ B 放弃，rc=4
换主成功：holder=B epoch=2 value=0 lease=300ms（部分同步假设生效）
ERR 陈旧写入被挡： fencing 拒绝：旧 epoch=1 < 当前 epoch=2
```

失败路径：错口令 `Error 1045`（rc=2）、租约未到（rc=4）、旧 epoch 写入（rc=3）。可退：`-seed` 用 `UPSERT` 把自有 `flp222_*` 两表复位；`-dry-run` 完全不写库。实验只创建/写入自己的表，不删任何既有对象。

## 边界

- 原理版只演示不可区分性，不是通用共识正确性证明；完整 FLP 证明需要交换性引理。
- 生产版是单写者租约 + fencing token，不是完整 Raft/Paxos；活性依赖「延迟最终小于租约」这一额外假设，安全性依赖 fencing。
- 时间戳由 MySQL 的 `NOW(3)` 生成，客户端只负责等待；这样本机与远程时区不同也不会误判租约。

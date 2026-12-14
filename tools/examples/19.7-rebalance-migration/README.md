# 19.7 再平衡与数据迁移 · 示例区

对应正文：[19.7 再平衡与数据迁移](../../../v2/L1-分布式原理/19-数据分区/19.7-再平衡与数据迁移.md)。

本目录两层演示：

- `main.go` —— 原理版：纯 Go，无外部依赖，跑完 copy → catchup → switch → rollback，并模拟「追不平」。
- `prod/` —— 生产版：Redis Cluster 7.4.1 在线迁移 2000 个槽的回显，含 MOVED / ASK / CROSSSLOT 三条真实失败与一次真实回滚。

## 一、原理版

前置：Go 1.21+（本机实测 go1.27.1 darwin/arm64，远程 go1.24.5 linux/amd64 逐字一致）。

```bash
cd tools/examples/19.7-rebalance-migration
go run main.go
```

真实回显（`raw.txt`）：

```
copy     lastKey=10 old=10 moved=10 backlog=0 owner=old
writes   old=12 moved=10 backlog=4 owner=old
catchup  old=12 moved=12 backlog=0 owner=old v2=1
switch   old=13 moved=13 backlog=0 owner=new
rollback old=13 moved=13 owner=old v2=2
lag1=3 lag2=6 lag3=9 lag4=12
```

逐行对账：

| 输出 | 手算依据 |
|---|---|
| `copy old=10 moved=10` | 旧节点 10 行，全量拷完 |
| `writes old=12 moved=10 backlog=4` | 4 条写：更新 id=2/3，新增 id=11/12；旧 10+2=12，新还是 10，日志积压 4 |
| `catchup moved=12 backlog=0 v2=1` | 回放 4 条，新库补上 id=11/12、id=2 版本追到 1 |
| `switch old=13 moved=13` | 双写新增 id=13，两边都 13 行 |
| `rollback old=13 v2=2` | 切回旧节点后 id=2 的版本是双写时的 2，没丢写 |
| `lag1..4 = 3/6/9/12` | 每轮写 5 条、只回放 2 条，积压每轮 +3 |

浮动说明：输入钉死（10 行 + 4 条写 + 2 条切换期写），输出在任意 Go 版本上可复现。改 `writes`、`for round` 次数或速率会得到别的积压数，属预期。

## 二、生产版 `prod/`

前置：一台能跑 Docker 的 Linux 主机（本次实测 Ubuntu 22.04 / Docker 29.10.2），`redis:7.4.1` 官方镜像。

- `setup.sh`：建 `luban197-net` 网络、4 个 `luban197-redis-710*` 容器、三主集群、灌 3000 个 key、加入第 4 个节点。
- `migrate.sh`：把 2000 个槽从 7100 迁到 7103，跑三条失败路径，再搬回 7100。
- `raw-prod-setup.txt`：搭建与第一次 reshard 的全部回显（含一次失败，见下）。
- `raw-prod.txt`：正式迁移、失败路径与回滚的全部回显。
- `raw-prod-hashtag.txt`：hash tag 让多 key 落到同一槽的实测回显。

```bash
ssh root@<your-host> 'bash -s' < prod/setup.sh
ssh root@<your-host> 'bash -s' < prod/migrate.sh
```

脚本里的容器名、节点 ID、IP 都来自本次实测；换一台机器请用 `CLUSTER NODES` 查出的自己的 ID 替换 `ID7100` / `ID7103`，其余命令不变。实验结束后容器与网络均保留，未删除远程任何既有内容。

### 2.1 迁移前后

```
before node-7100 dbsize=1000   before node-7103 dbsize=0
after  node-7100 dbsize=631    after  node-7103 dbsize=369
7100: 2002-5460        7103: 0-2001
```

迁走的 369 个 key = 7100 少的那 369 行；2000 个槽里并非每个槽都有 key，所以「槽数 2000」≠「key 数 2000」。

### 2.2 三条真实失败

```
MOVED 509 172.28.0.5:7103          # 旧节点 7100 直接 GET user:12
v12                                # redis-cli -c 跟随重定向后
CROSSSLOT Keys in request don't hash to the same slot   # MSET user:100 a user:200 b
ASK 3039 172.28.0.5:7103           # 槽 3039 设为 MIGRATING 后，旧节点读 user:3006
OK                                 # ASKING；随后 GET 返回空，该 key 本就不存在
```

### 2.3 回滚

```
rollback node-7100 dbsize=1000     rollback node-7103 dbsize=0
7100: 0-5460                       7103: slave
GET user:12 -> v12
```

节点 7103 交回全部槽后被标成 slave；读写回到 7100，抽样 key 仍可读到原值。

### 2.4 第一次 reshard 的失败（真实坑）

`raw-prod-setup.txt` 里第一次 reshard 在槽 0 报：

```
clusterManagerMoveSlot failed: ERR Unknown node 6fc9465eaded2af4e179cbe56abf7038a07adf14
```

新节点刚加入、槽状态还没稳定时容易撞上；本次用 `CLUSTER SETSLOT <slot> STABLE` 清掉残留的 MIGRATING / IMPORTING 标记后重试成功。`CLUSTER SETSLOT ... NODE` 只能改归属，清不掉迁移标记——这是两个不同命令。

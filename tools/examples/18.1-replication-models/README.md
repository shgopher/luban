# 18.1 复制模型 · 示例区

对应正文：[18.1 复制模型：单主 / 多主 / 无主](../../../v2/L1-分布式原理/18-数据复制/18.1-复制模型-单主-多主-无主.md)。

两个演示对应正文的「原理版」和「生产版」：

- `main.go` + `gossip.go` —— 原理版：三笔整数账 + gossip 收敛统计，纯 Go 标准库。
- `prod/run.sh` —— 生产版：MySQL 8.0.46 单主一从与双主冲突的可跑脚本；真实回显在 `prod/raw-prod.txt`。

## 一、原理版

前置：Go 1.21+（本机实测 go1.27.1 darwin/arm64，远程 go1.24.5 linux/amd64）；无需外部依赖。

```bash
cd tools/examples/18.1-replication-models
go run main.go
go run gossip.go
```

真实回显（`raw.txt`）：

```
A 单主异步: 200 QPS x 30s = 6000 个已提交写可能丢
B 多主同 key: 10 x 10 x 0.015 = 1.5 次/秒 (两地各 10 次/秒, 单向延迟 15ms)
C 读写 quorum: N=3..7 共 80 组 W+R>N, 其中 19 组允许两次写落在不相交副本上
N=100    fanout=3  轮数 中位= 6 p95= 7  消息 中位=   732  每节点均摊=7.3
N=1000   fanout=3  轮数 中位= 8 p95= 9  消息 中位=  8511  每节点均摊=8.5
N=10000  fanout=3  轮数 中位=11 p95=11  消息 中位=124530  每节点均摊=12.5
```

要点：

- A 是「已提交但没送到从库的写」的估算，不是每次故障都精确丢 6000 个；改 QPS 或切换时长就改结果。
- B 的 `1.5 次/秒` 来自 `10×10×0.015`，两地各 10 次/秒、单向延迟 15ms；它描述的是**同一个 key** 的冲突机会。
- C 枚举 `N=3..7` 的全部 `(W,R)`：`W+R>N` 共 80 组；其中 `2W<=N` 的 19 组允许两次成功的写落在完全不相交的副本集合上。改枚举范围数字会变，正文的 80/19 只对这个范围成立。
- gossip 随机数种子固定为 5、每档 500 轮、fanout=3；两端逐字一致。改种子或轮数会变，属预期。

远程复核：把两个 `.go` 文件传到 `/tmp/luban181-verify/` 后 `go run`，输出与本机逐字一致；远程目录保留，未删除远程任何内容。

## 二、生产版

前置：Docker（本机实测 29.9.2，`mysql:8.0.46`）。端口占用：13311（单主）、13312（从库）、13313/13314（双主）。

```bash
cd tools/examples/18.1-replication-models
bash prod/run.sh
```

脚本会新建两个网络与四个容器，并依次演示：

1. 单主一从：从库追平；停掉复制后主库写 v3，从库仍读 v2；恢复后读 v3。
2. 失败路径：应用账号直写从库 → `ERROR 1290 (HY000)`。
3. 双主：`auto_increment_increment=2` + 偏移 1/2，两地各写一行都不撞主键，两行双向收敛。
4. 失败路径：同一个 `id=7` 两地同时写 → 两边 SQL 线程停、`LAST_ERROR_NUMBER: 1062`、`Duplicate entry '7' for key 'price.PRIMARY'`。
5. 恢复：按报错里的 `end_log_pos` 跳过冲突事务，再按业务规则「dc1 赢」在 dc2 手工合并，两边重新收敛。
6. 可退：`STOP REPLICA; RESET REPLICA ALL; SET GLOBAL super_read_only=ON;` 把 dc2 退回只读单机。

所有真实回显见 `prod/raw-prod.txt`。`prod/run.sh` 只在本机建容器/网络；结束时容器保留以便复核，如需清理用脚本最后一行提示的命令。

浮动说明：binlog 文件名/位点、错误里的 `end_log_pos`、时间戳会随重复运行变化；正文引用的是数值关系（1062、1290、v2/v3、id 1/2/7），不要求位点逐字相同。宿主同时跑多个实验容器时，个别容器可能被回收为 `Exited (137)`，`docker start <容器名>` 后数据与位点保留，按脚本续跑即可。

## 三、gossip 模式补充演示

对应正文 gossip 段的 push / pull / push-pull、重复抑制与消息老化说明。程序在 `modes/main.go`，纯 Go 标准库：

```bash
cd modes
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go   # 输出见 ../raw-modes-local.txt
```

`raw-modes-local.txt` 要点：

- 100 个节点（环形保底边 + 固定种子随机边）：push fanout 2/3/4 分别 13/8/7 轮覆盖全员，消息 200/300/400。
- 去重对比：`dedup=true` 8 轮 300 条；`dedup=false` 跑到 200 轮上限累计 58695 条。
- 老化：TTL=1 覆盖 4/100，TTL=2 覆盖 13/100，TTL=4 覆盖 68/100，TTL=8 覆盖 100/100。
- pull：fanout=1 需 10 轮、1540 条消息；push-pull：fanout=3 需 4 轮、2400 条消息。
- 双向数据场景：只让 A 联系 B 一次，push 只补 B，pull 只补 A，push-pull 两边都补。

输出只依赖整数运算和固定种子，任何机器应逐字一致；改节点数、fanout、TTL 或种子会按规则变化。

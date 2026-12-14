# 17.6 CAP 之后的补充理论：示例区

对应正文：[17.6 CAP 之后的补充理论：可用性、协调边界](../../../v2/L1-分布式原理/17-CAP与PACELC/17.6-CAP之后的补充理论.md)

## 原理版：两个分区、三笔账

- 文件：`principle/main.go`（40 行，只用 Go 标准库）
- 跑法：`cd principle && go run main.go`
- 真实回显：`principle/raw.txt`（本机 Go 1.27.1 / darwin）与 `principle/raw-remote.txt`（远程 Go 1.24.5 / linux）；两处输出逐字一致，`go vet main.go` 无告警。
- 固定输入：A 有用户 `u1 u2 u3`、金额 300、取款 60；B 有用户 `u3 u4`、金额 200、取款 60；开户余额 100。
- 手算对账：金额 300+200=500；分别计数 3+2=5，集合并后 4（多算 1）；两侧各判 100−60=40 ≥ 0，合并 100−60−60=−20。

```text
分区 A：用户 [u1 u2 u3]，金额 300，取款 60
分区 B：用户 [u3 u4]，金额 200，取款 60

① 金额：300 + 200 = 500，直接相加就是全局值
② 人数：|A|+|B|=5，集合并=4 [u1 u2 u3 u4]，多算 1
③ 取款：A 判 100-60=40>=0，B 判 100-60=40>=0
   合并：100-60-60=-20 < 0，不变式「余额 >= 0」被破坏
```

## 生产版：两台 Redis 7.4.1

- 脚本：`prod/run.sh`；完整回显：`prod/raw-prod.txt`
- 前置：远程 Linux，Docker 29.10.2，镜像 `redis:7.4.1`；两个专用容器 `luban176-redis-a`（宿主 16379）与 `luban176-redis-b`（宿主 16380），各自使用 14 号库。
- 启动命令（只创建容器，不删除远程任何内容）：

```bash
docker run -d --name luban176-redis-a -p 16379:6379 redis:7.4.1
docker run -d --name luban176-redis-b -p 16380:6379 redis:7.4.1
```

- 跑法：`bash prod/run.sh`（在已启动容器的远程机器上执行）
- 可退：脚本最后执行 `docker stop` 停掉两个专用容器，再 `docker start` 恢复；只停止、不删除，也不碰其它库。

```text
A GET amount:a -> 300 ；B GET amount:b -> 200 ；合计 500
A SMEMBERS users:a -> u1 u2 u3
B SMEMBERS users:b -> u3 u4
分别计数 3 + 2 = 5 ；客户端集合并后 SCARD users:merged = 4
A 判 100-60=40 >= 0 ；B 判 100-60=40 >= 0
合并：100-60-60=-20 < 0
A SET alice:u1 1 NX -> OK
B SET alice:u1 1 NX -> OK
```

- 失败路径：`INCRBY users:a 1` 触发 `WRONGTYPE`；连错端口触发 `Connection refused`，两条都有真实回显。
- 浮动说明：脚本用 `SET` 固定金额、余额与取款快照，重复运行不会把计数翻倍；`users:a` / `users:b` 的成员用 `SADD` 写入，重复运行返回 0 而不是 3 / 2；`NX` 那两行在第二次运行时会变成空行（nil），那正好演示单节点唯一性生效。容器重启后数据是否仍在取决于 Redis 持久化配置，本演练不依赖它。
- 范围说明：两个实例模拟分区两侧；跨实例没有一条 Redis 命令能直接求并集，脚本用客户端读 B 的成员再写回 A，这一步的搬运成本就是免协调的账单。

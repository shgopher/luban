# 32.4-event-sourcing：事件溯源的两层演示

对应 [32.4 事件溯源](../../../v2/L2-架构风格/32-数据模式/32.4-事件溯源.md)。两层各自独立可跑：

- `principle/`：纯 Go 标准库，20 万条事件的全量回放 vs 快照 + 尾部，回答「它怎么动」。
- `production/`：SQLite 3.46.0 + `modernc.org/sqlite v1.34.5`，真库追加、快照、两条失败路径与回滚，回答「怎么上线」。

两层用同一条账户流 `+100 / −30 / +30 → 100` 做对账；20 万条那组是原理层单独的压力样本，正文已注明。

## 原理版

```bash
cd tools/examples/32.4-event-sourcing/principle
go run .          # 输出见 raw.txt（同目录，连跑 5 次）
```

一次回显（run 1）：

```text
三条事件 +100/-30/+30 的回放余额 = 100

快照位置                需回放条数       耗时(ms)         余额
0%（无快照）            200000        0.135      85712
50%                100000        0.067      85712
90%                 20000        0.013      85712
99%                  2000        0.001      85712

全量结果=85712，90% 快照结果=85712，一致：true
全量耗时=0.135 ms，单条约 0.68 ns（纯内存基准，仅作比例参照）
假设生产单条 50µs（DB 读 + 反序列化），RTO=30 秒 → 快照间隔 ≤ 600000 条
```

浮动说明：本机 5 次全量耗时在 0.130–0.138 ms，绝对毫秒数随机器负载漂；能复现的是「回放条数减半，耗时大致减半」的线性形状与「全量 == 快照+尾部」的一致性。

## 生产版

```bash
cd tools/examples/32.4-event-sourcing/production
go mod download          # 首次需要拉依赖，已钉死版本
rm -f es324.db           # 只删本示例自己生成的演示库
go run . -cmd init
go run . -cmd append -type deposited -delta 100
go run . -cmd append -type withdrew -delta -30
go run . -cmd append -type deposited -delta 30
go run . -cmd rebuild
go run . -cmd snapshot
go run . -cmd append -type deposited -delta 5
go run . -cmd rebuild
go run . -cmd dup -seq 2 -delta 999          # 失败路径 1：重复 seq
go run . -cmd bad-snapshot -seq 5            # 写入旧格式快照
go run . -cmd rebuild                        # 失败路径 2：拒绝加载
go run . -cmd rollback -seq 2                # 可退：删掉 seq>2 的事件与快照
go run . -cmd rebuild
```

真实回显见 `production/raw.txt`。关键几行：

```text
SQLite 引擎版本=3.46.0，Go 驱动=modernc.org/sqlite v1.34.5
无快照，从头回放 3 条，余额=100，耗时=83µs
已写快照 seq=3，state={"balance":100}
从快照 seq=3 回放尾部 1 条，余额=105，耗时=39µs
ERROR dup: constraint failed: UNIQUE constraint failed: events.stream_id, events.seq (1555)
ERROR rebuild: 快照版本不匹配：快照由 old-driver-v0 写入，当前驱动 modernc.org/sqlite v1.34.5；拒绝加载，避免按旧格式算错
已退到 seq=2：余额 105 → 70（同时删除 seq>2 的快照）
```

`耗时` 是微秒级本地调用，换机器会漂；余额与报错文本是可逐字对账的。生产版二进制另在本机交叉编译为 `GOOS=linux GOARCH=amd64`，在 Linux 6.8（Go 1.24.5 主机，只负责运行）上跑出同样的版本号、余额 105 与同样的两条报错；远程目录只做了创建和写入，未删除任何对象。

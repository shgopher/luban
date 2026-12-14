# 15.4-gc-tuning：三色标记、GC 目标与软内存上限的真机账

[15.4 GC 原理与调优](../../../v2/L0-运行时底座/15-语言运行时/15.4-GC原理与调优.md) 的配套实验。两层分开跑：原理版只算颜色与目标堆，生产版让真实 Go runtime 报出它读到的配置与 GC 轨迹。

## 原理版

```bash
cd principle
go run main.go            # 输出与 raw-local.txt 逐字一致
go vet main.go
```

固定输入：对象图 1→2、1→3、3→4；扫完黑 2 后用户代码加边 2→5、删边 3→4；`live=8MiB roots=2MiB`。

关键回显（完整版见 `raw/principle-local.txt`；远程 Go 1.24.5 除一行 `/tmp` 提示外逐字一致）：

```text
result  barrier=false live=[1 2 3] swept=[4 5]
result  barrier=true  live=[1 2 3 4 5] swept=[]
GOGC=50  goal=13MiB
GOGC=100 goal=18MiB
GOGC=200 goal=28MiB
GOGC=200 + 软上限 20MiB -> 实际目标不超过 20MiB
```

没有屏障时白 5 被误回收；插入屏障把新指向的 5 标灰，删除屏障把被覆盖的旧对象 4 标灰（保守多留一轮）。目标堆按 Go 1.18+ 公式 `live+(live+roots)*GOGC/100` 算，根不能漏。

## 生产版

```bash
cd prod
sh run.sh local            # 回显写入 ../raw/*-local.{out,err}
```

环境：本机 Go 1.27.1 / darwin arm64，远程 Go 1.24.5 / linux amd64，两端都钉 `GOMAXPROCS=2`。源码只读 `GOGC` / `GOMEMLIMIT` 并保住 8 MiB live heap，随后丢弃 200 次 1 MiB 分配；`GODEBUG=gctrace=1` 的原始 stderr 一行不改落在 `raw/`。

程序打印的**配置行**两端逐字一致（只有 `version=` 一行随机器变）：

```text
env GOGC=100 GOMEMLIMIT=unset runtime GOGC=100 GOMEMLIMIT=9223372036854775807 live-heap=8MiB done churn=200x1MiB
env GOGC=off GOMEMLIMIT=20MiB runtime GOGC=-1 GOMEMLIMIT=20971520 live-heap=8MiB done churn=200x1MiB
```

本机这一轮的 `gc` 行数（`grep -c '^gc ' raw/<name>-local.err`）：

| 配置 | GC 次数 | 说明 |
|---|---:|---|
| `GOGC=100` | 27 | 基线 |
| `GOGC=50` | 55 | 目标堆减半，次数约翻倍 |
| `GOGC=200` | 13 | 目标堆翻倍，次数约减半 |
| `GOGC=off` | 0 | 无软上限时 GC 真关 |
| `GOGC=off` + `GOMEMLIMIT=20MiB` | 39 | 软上限仍触发 GC |
| `GOMEMLIMIT=4MiB`、8MiB live、20 次 churn | 77 | 存活堆贴住上限，次数暴涨 |
| 回退 `GOGC=100`、无上限、同样 20 次 churn | 4 | 可退后的对照 |

失败路径（`raw/bad-limit-local.err` / `raw/bad-limit-remote.err` 逐字一致，退出码 2）：

```text
GOMEMLIMIT=bogus
fatal error: malformed GOMEMLIMIT; see `go doc runtime/debug.SetMemoryLimit`
```

一条完整 `gctrace` 行（本机 `raw/gogc200-local.err`）：

```text
gc 2 @0.000s 5%: 0.011+0.056+0.001 ms clock, 0.094+0.030/0.032/0+0.014 ms cpu, 23->23->8 MB, 23 MB goal, 0 MB stacks, 0 MB globals, 2 P
```

三段 `ms clock` 依次是 mark setup 的 STW、并发标记、mark termination 的 STW；暂停的是第一段和第三段，不是前两段。

## 浮动说明

- `gctrace` 的毫秒数、`@` 时间、GC 次数、序列尾行是否写满，随机器负载与 Go 版本漂；正文用「同机同负载的相对次数」和完整行做证据，不把毫秒当常数。
- Go 1.24.5 与 1.27.1 的 `gctrace` 都含 `MB stacks / MB globals` 字段，但数值随 goroutine 栈变化。
- 远程实验只新建 `/tmp/luban154-verify-20261214/` 与 `/tmp/raw/`，未删除远程任何内容；登录走已配置公钥，用户提供的口令未用、未落盘。
- Green Tea GC 的回退开关 `GOEXPERIMENT=nogreenteagc` 是**构建时**开关，Go 1.25 之前不存在；本机 Go 1.27.1 仍接受该开关，远程 Go 1.24.5 不适用。官方预期该退出项会被移除，别把它当长期配置。

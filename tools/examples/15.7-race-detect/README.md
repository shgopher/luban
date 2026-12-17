# 15.7 竞态检测与数据竞争：可运行示例

对应正文：[15.7 竞态检测与数据竞争](../../../v2/L0-运行时底座/15-语言运行时/15.7-竞态检测与数据竞争.md)。

两个独立演示，回答两个不同的问题：

- `principle/` —— 「happens-before 怎么判断两次访问是不是竞争」：41 行 Go，用两个 goroutine 的向量时钟跑两个场景——没有同步（`race=true`）和加了 channel 边（`race=false`），不需要 `-race` 也能跑。
- `prod/` —— 「真实 Go 工具链上怎么复现、哪里会失效、代价多大」：`-race` 报告、退出码 66、并发写 map 的 fatal error、交叉编译开 `-race` 的 cgo 报错，以及 mutex / atomic 基准与峰值内存对比。

## 跑法

原理版（只用标准库，Go 1.21+）：

```bash
cd principle
go run .
```

生产版（只在本目录用 `go run` / `go test`，临时二进制写 `/tmp` 并在脚本末尾删除）：

```bash
cd prod
bash run.sh            # 原始回显写到 ../raw/prod-local.txt
go run -race ./fixes   # 三种修法各 4000，无 DATA RACE
```

## 真实输出

`principle/main.go` 的回显（`raw/principle-local.txt`）：

```text
no-edge   write=[1 0] read=[0 1] happens-before=false race=true
chan-edge write=[1 0] read=[2 2] happens-before=true race=false
```

`prod/run.sh` 的关键回显（完整版见 `raw/prod-local.txt`；环境 Go 1.27.1 / darwin arm64 / Apple M1）：

```text
counter = 222197 期望 1000000

WARNING: DATA RACE
Read at 0x00010294fac8 by goroutine 6:
  main.main.func2()
      .../prod/racepair/main.go:13 +0x68

Previous write at 0x00010294fac8 by goroutine 5:
  main.main.func1()
      .../prod/racepair/main.go:12 +0x68
...
Found 1 data race(s)
exit status 66

go: -race requires cgo        # GOOS=linux CGO_ENABLED=0 go build -race
exit=2

BenchmarkMutexAdd-8    6106165    84.08 ns/op   # 无 -race：83.77 / 84.08 / 83.95
BenchmarkAtomicAdd-8  14197878    42.05 ns/op   # 无 -race：42.05 / 41.47 / 39.00
BenchmarkMutexAdd-8    1291873   435.50 ns/op   # 有 -race：435.5 / 435.5 / 436.2
BenchmarkAtomicAdd-8   2585066   268.60 ns/op   # 有 -race：268.6 / 281.4 / 274.0

-- plain
counter = 207121 期望 1000000
        0.17 real             5488640  maximum resident set size
-- race
counter = 608287 期望 1000000
Found 2 data race(s)
        1.18 real            27983872  maximum resident set size
```

`prod/fixes`（互斥锁 / atomic / channel 三种修法，各 4 个 goroutine × 1000 次）的输出：

```text
mutex   : 4000
atomic  : 4000
channel : 4000
```

## 会漂的数与不会漂的数

- **不会漂**：`principle` 两行输出；`racepair` 的 `Found 1 data race(s)` 与退出码 66；`GOOS=linux CGO_ENABLED=0 go build -race` 的 `-race requires cgo`（退出码 2）；`maprace` 的 `fatal error: concurrent map writes`。
- **会漂**：`counter` 每次的计数值（交错不同，常见 15 万～65 万）；`-race` 报告里的地址、goroutine 编号、行偏移；benchmark 的 ns/op；峰值内存与耗时。正文引用时按本机那一次的快照写，比较倍率而不是绝对值。
- 本机 macOS 上 `CGO_ENABLED=0 go build -race` 能成功，但 `GOOS=linux CGO_ENABLED=0` 交叉编译会报 `-race requires cgo`；CI 里用 Linux 容器时按后者的判据准备 gcc/clang。

## 清理

`run.sh` 结束会删掉 `/tmp/racedemo-*`；其余只产生 `raw/` 下的回显文件，没有常驻进程。
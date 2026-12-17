# 15.9-fold：把 `perf script` 的栈折叠成火焰图的输入

[15.9 性能剖析工具链：火焰图、perf、eBPF](../../../v2/L0-运行时底座/15-语言运行时/15.9-性能剖析工具链.md) 的配套代码。

它只做两件事：把「叶子在前」的栈翻成「根在前」，按栈聚合计数；顺便统计 `[unknown]` 占比。
真正的 `stackcollapse-perf.pl` 还处理内联、进程名、容器 ID，但核心就是这两步。

## 跑法

```bash
cd tools/examples/15.9-fold
go run .
```

环境：Go 1.27.1、Apple M1、macOS 15.6。只用标准库，无依赖。
程序里内嵌了一段 9 个样本的模拟 `perf script` 输出，**不依赖 perf**，任何机器上输出都一样。

## 完整输出（`go run .`）

```text
== 折叠后的栈（folded，可直接喂 flamegraph.pl）==
runtime.goexit;testing.(*B).runN;main.BenchmarkHash;main.hotHash                 3
testing.(*B).runN;main.BenchmarkBlock;runtime.chanrecv1                          2
[unknown]                                                                        1
runtime.netpoll;runtime.epollwait                                                1
testing.(*B).runN;main.BenchmarkMutex.func1;sync.(*Mutex).Unlock                 1
testing.(*B).runN;main.allocHot;runtime.mallocgc                                 1

== self time（叶子函数）==
main.hotHash                           3   33.3%
runtime.chanrecv1                      2   22.2%
[unknown]                              1   11.1%
runtime.epollwait                      1   11.1%
runtime.mallocgc                       1   11.1%
sync.(*Mutex).Unlock                   1   11.1%

样本 9；未知符号 1（11.1%）
采样频率 99Hz × 30s ≈ 2970 个样本（这里压缩成 9 个演示）
```

## 三个能对上的点

| 输出 | 对应正文 | 该记的结论 |
|---|---|---|
| 折叠后的 6 条栈，计数合计 9 | 「折叠只做两件事」 | 翻转 + 按 `root;child;leaf` 聚合；顺序反了，火焰图会上下颠倒 |
| `[unknown] 1（11.1%）` | 「未知符号必须报警」 | 11% 的无名地带会变成图上一块空白，不统计就会把「没符号」误读成「没热点」 |
| `99Hz × 30s ≈ 2970` | 「采样频率决定分辨率」 | 9 个样本只能演示流程；真实场景 2,970 个样本，1% 的差异仍在噪声边缘 |

## 会漂的数与不会漂的数

- **不会漂**：折叠结果、self time 百分比、未知符号占比。输入是固定的 9 个样本。
- **会漂**：真实 perf 采到的样本数、栈深度、`[unknown]` 比例。它们取决于 `-F`、进程负载、符号表和栈回溯方式。

## 清理

`go run` 的编译缓存在 `$GOCACHE`，本目录不产生其它文件，删不删都行。

## 原理版（正文 40 行版本）

正文「原理版：40 行折叠器」贴的是 `principle/main.go`：同样的 9 个样本，输入换成每行一个样本的等价写法，代码压到 40 行，输出与上面的折叠结果完全一致。跑法：

```bash
cd principle
go run .
```

本机回显见 `raw/principle-local.txt`。

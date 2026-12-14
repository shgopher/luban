# 15.6-principle：四种原语的最小原理版

[15.6 并发原语：channel、context、sync](../../../v2/L0-运行时底座/15-语言运行时/15.6-并发原语.md) 的原理层配套代码：同一份输入（3 个任务 / 2000 次自增 / 30ms 截止），四种原语各跑一遍，输出确定。

```bash
cd tools/examples/15.6-principle
go run .
```

本机环境：Go 1.27.1、Apple M1、macOS 15.6；远程复核：Go 1.24.5、linux/amd64、1 vCPU（Ubuntu 24.04）。两处 `go run .` 输出逐字一致：

```text
channel: count=3 sum=6
mutex: n=2000
atomic: n=2000
context: context deadline exceeded
```

手算对照：

| 原语 | 输入 | 手算 | 实际输出 |
|---|---|---|---|
| channel | 依次发 1、2、3，`cap=2` | 第三发要等消费者取走一个；收 3 次，`count=3`、`sum=1+2+3=6` | `count=3 sum=6` |
| Mutex | 2 个 goroutine 各加 1000 次 | 临界区串行，`n=1000+1000=2000` | `n=2000` |
| atomic | 同一 goroutine 加 2000 次 | `Add` 不可分割，`n=2000` | `n=2000` |
| context | 30ms 截止，工作假装 200ms | 先到的是 `Done()`，`Err()` 为 `context deadline exceeded` | `context: context deadline exceeded` |

`sum=6` 与两个 `n=2000` 是确定值；`context deadline exceeded` 的文字由标准库固定，不随机器变。远程 1 vCPU 上同样成立，说明这四条是语义，不是本机性能现象。

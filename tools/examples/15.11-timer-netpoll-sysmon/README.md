# 15.11-timer-netpoll-sysmon：定时器堆、网络轮询、系统监控

[15.11 定时器、网络轮询与系统监控](../../../v2/L0-运行时底座/15-语言运行时/15.11-定时器网络轮询与系统监控.md) 的配套代码。原理版用 12 个整数 tick 走一遍三条生命线各自「什么时候把 G 放回队列」；生产版用真 TCP 连接复现 `i/o timeout`、EOF、goroutine 阻塞态、`schedtrace` 与 `GODEBUG` 版本地雷。

## 原理版：12 个 tick 的整数账

```bash
cd principle
GO111MODULE=off go run main.go
```

输入写死：`A/B/C` 三个一次性 timer 落在 tick 2/5/7，`T` 是周期 4 的 Ticker 落在 4/8/12；两个 fd 分别在 tick 3/7 就绪；模型把 sysmon 的 10ms 上限压成 4 个 tick，并在第 12 tick 强制 GC。不取系统时间、不用随机数。

本机 Go 1.27.1 / darwin arm64 与远程 Go 1.24.5 / linux amd64 的 `raw.txt` 逐字一致：

```text
tick=02 timer=A
tick=03 net=fd7->G1
tick=04 timer=T(period=4) sysmon=check(busy=4)+retake
tick=07 timer=C net=fd9->G2
tick=12 timer=T(period=4) sysmon=check(busy=4)+retake+forceGC
totals: timer_fire=6 net_ready=2 sysmon_retake=3 force_gc=1
```

会漂的部分：没有。换一组刻度，改 `main.go` 顶部的三张 map。

## 生产版：真 TCP 连接 + 运行时观测

```bash
cd prod
sh run.sh          # 只在本机回环 127.0.0.1 起进程；只写当前目录的 probe 二进制
```

前置：两端都要有 Go（本机 1.27.1 / 远程 1.24.5）。`probe.go` 在 `127.0.0.1:0` 监听，服务端 `SetReadDeadline(now+250ms)`；客户端四种模式：`normal` 20ms 后写 `ping`，`timeout` 保持连接不发字节，`eof` 直接关连接，`snapshot` 阻塞期间打印 goroutine 栈。

关键回显（完整原文见 `prod/raw-local.txt`、`prod/raw-remote.txt`）：

```text
# 两端一致的三行结论
mode=normal read_ok=4B payload=ping elapsed_bucket=lt50ms
mode=timeout read_err=i/o timeout elapsed_bucket=ge250ms
mode=eof read_err=EOF elapsed_bucket=lt50ms

# 两端都看到 Read 停在 IO wait
goroutine 7 [IO wait]:
internal/poll.(*FD).Read(...)
net.(*conn).Read(...)

# GODEBUG=schedtrace=100：0ms 与 100ms 左右的调度行（数值会漂）
SCHED 0ms: gomaxprocs=8 idleprocs=6 ...       # 本机
SCHED 103ms: gomaxprocs=8 idleprocs=8 ...     # 本机
SCHED 0ms: gomaxprocs=1 idleprocs=0 ...       # 远程
SCHED 106ms: gomaxprocs=1 idleprocs=1 ...     # 远程

# 无效值被静默忽略（两端一致）
exit=0 first_line=mode=normal read_ok=4B payload=ping elapsed_bucket=lt50ms

# 同一条 GODEBUG 命令，两端分叉
exit=2 first_line=fatal error: removed GODEBUG "asynctimerchan" set to old value "1" ...  # Go 1.27
exit=0 first_line=mode=normal read_ok=4B payload=ping elapsed_bucket=lt50ms                # Go 1.24
```

会漂的部分：毫秒数、`gomaxprocs`、goroutine 编号、内存地址。正文只取两端一致的结论行，完整原始输出留在 raw 文件里。远程在 `/tmp/luban1511-verify-20261214/prod/` 运行；只新建目录和文件，未删除远程任何内容。

可退：去掉 `GODEBUG` 前缀即回到默认的同步 timer channel；`go.mod` 里不写 `asynctimerchan` 的 `//go:debug` 指令；生产上把 deadline 换成 `context.WithTimeout` 也能拿到同样的取消语义，只是底层仍落到 timer 与 netpoll。脚本结束只退出自己启动的进程，不改变系统设置。

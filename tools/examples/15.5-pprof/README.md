# 15.5-pprof：采样剖析、CPU 与堆、阻塞与互斥

[15.5 pprof：采样剖析、CPU 与堆、阻塞与互斥](../../../v2/L0-运行时底座/15-语言运行时/15.5-pprof.md) 的配套代码。原理版用 10 个整数 tick 走一遍「采样器记什么、不记什么」，生产版用真 `net/http/pprof` 服务抓五种 profile，复现空 block、无鉴权两条失败路径，并验证可退。

## 原理版：10 个 tick 的手算账

```bash
cd principle
GO111MODULE=off go run main.go
```

输入写死为 10 个 tick：7 个在 CPU 上（`handle` 2、叶子 `sha256.block` 4、`mallocgc` 1），3 个在等数据库（`dbWait`）。不取系统时间、不用随机数，输出可逐字复跑。本机 Go 1.27.1/darwin arm64 与远程 Go 1.24.5/linux amd64 一致（`raw.txt` / `raw-remote.txt` 逐字 diff 通过）：

```text
10 tick @100Hz=100ms: on-CPU=7 off-CPU=3
flat: sha256.block=4 handle=2 mallocgc=1 dbWait=0
cum:  handle=7 hotHash=4
heap: alloc_space=1000KB inuse_space=3KB
block: 10+20+30=60ms mutex: Unlock 栈记 80ms
```

会漂的部分：没有。要换一组时间线，改 `main.go` 顶部的 `ticks` 切片。

## 生产版：真 HTTP 服务 + 五种 profile

```bash
cd prod
sh run.sh          # 或 GO111MODULE=off sh run.sh（远程 /tmp 下有 go.mod 时）
```

前置：两端都要有 Go（本机 1.27.1 / 远程 1.24.5）、curl；脚本在 `127.0.0.1:6060` 起服务，只结束自己启动的 PID，不删除任何文件或容器。`server.go` 用标准库 `net/http/pprof`，四路 goroutine 竞争同一把锁、一路算 sha256 并周期性分配、一路在无缓冲 channel 上等待；`BLOCK_RATE=1` 时才打开 block / mutex 采样。

关键回显（完整原文见 `prod/raw-prod.txt` 与 `prod/raw-prod-remote.txt`）：

```text
# 失败路径 1：采样率默认 0
File: luban155-server
Type: delay
Showing nodes accounting for 0, 0% of 0 total

# 失败路径 2：端点无鉴权
http_code=200

# 打开采样率后：本机 CPU，sha256 叶子函数出现
Duration: 3.10s, Total samples = 790ms (25.48%)
      20ms  2.53%  crypto/internal/fips140/sha256.blockSHA2

# 远程 CPU，同一叶子函数（时长与占比不同）
Duration: 3s, Total samples = 140ms ( 4.67%)
      40ms 28.57%  crypto/internal/fips140/sha256.blockSHANI

# 本机堆：流量与库存差一个数量级
Showing nodes accounting for 102.40MB, 99.03% of 103.41MB total    # alloc_space
Showing nodes accounting for 9810.37kB, 95.04% of 10322.38kB total  # inuse_space

# 两端 mutex：flat 全在 Unlock，业务栈在 cum
    3037us 95.09%     3037us 95.09%  runtime.unlock (partial-inline)  # 本机
    19.54s   100%   100%  sync.(*Mutex).Unlock (inline)               # 远程
         0     0%   100%     19.54s   100%  main.lockWork

# goroutine 快照
goroutine profile: total 9    # 其中 3 个卡在 main.lockWork 等锁
```

会漂的部分：采样时长、样本数、runtime 函数名（darwin `runtime.kevent` / linux `internal/runtime/syscall.Syscall6`）、堆的 alloc 与 inuse 比例（取决于 GC 时机）、goroutine 栈里的内存地址。这些差异两端回显都保留在 raw 文件里，正文只取共同结论。远程 Go 1.24.5 在 `/tmp` 下会提示忽略 go.mod，用 `GO111MODULE=off` 消除后原理版输出与本机逐字一致。

可退：脚本结束时结束自己启动的进程；再起一个默认实例，日志回到 `server up: block_rate=0`，采样率不跨进程保留。生产上降低采样频率用 `SetBlockProfileRate` / `SetMutexProfileFraction` 传更小的 fraction，或只在一台灰度实例上开。

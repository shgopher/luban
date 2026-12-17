# 11.15 同步原语与内存序：示例与原始回显

对应正文：[11.15 同步原语与内存序](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.15-同步原语与内存序.md)

环境：Docker 镜像 `golang:1.27.1-bookworm`（Go 1.27.1 / Debian 12），容器内核 `7.0.14-linuxkit`，架构 `aarch64`。所有程序只使用标准库，`GO111MODULE=off` 即可运行；没有修改宿主机任何设置，容器全部 `--rm`。

## 原理版

- 源码：`principle/main.go`
- 默认模式：4 个 goroutine × 100000 次 `i++`，对比自旋锁（CAS + Gosched）与 `sync.Mutex`，并做 200000 对 `data`/`ready` 发布-读取对照。
- `MODE=litmus`：只跑发布/读取对照。
- 回显：`raw/principle.txt`

```text
spinlock counter=400000 spins=41441 elapsed_ms=8
mutex counter=400000 elapsed_ms=34
litmus pairs=200000 stale=0
```

`spins`、耗时随机器负载浮动；判据是 `counter=400000`、`stale=0`。

## 生产版

- `prod/futex/main.go`：`MODE=futex` 启动 8 个 goroutine 竞争同一把 `sync.Mutex`，读 `/proc/self/status` 的 `voluntary_ctxt_switches` / `nonvoluntary_ctxt_switches` 做差；回显 `raw/futex-contended.txt`。
- `prod/wait/main.go`：持锁 5 秒再解锁，用于 `ps -T -o pid,tid,stat,wchan:20,comm` 观察阻塞线程的 `wchan=futex_do_wait`（Go 的 futex 实现对应内核等待点）。回显见正文生产版，未单独存文件。
- x86-64 交叉编译反汇编用 `GOARCH=amd64 go build` 加 `go tool objdump`，在实际 Go 版本上可看到 `LOCK XADDQ AX, 0(CX)`；本机容器是 aarch64，不原生运行 amd64 二进制。

## 失败路径

- `prod/fail/plain/main.go`：非原子 `n++`，回显 `raw/fail-plain.txt`：

```text
plain_counter=712719 expected=800000 lost=87281
pure_spin_1p counter=200000 elapsed_ms=2
```

  丢更新次数每次不同，不宜写成固定值。
- `prod/fail/vet/main.go`：复制 `sync.Mutex`，`GO111MODULE=off go vet .` 退出码 1，回显 `raw/fail-vet.txt`：

```text
main.go:7:11: assignment copies lock value to copyMu: sync.Mutex
```

- `prod/fail/dead/main.go`：AB/BA 死锁，`go run` 退出码 2，回显 `raw/fail-deadlock.txt`：

```text
fatal error: all goroutines are asleep - deadlock!
```

## 判定与边界

- `voluntary_delta` 明显大于 `nonvoluntary_now` 才能说明主要是自愿睡眠；归档回显是 `4858` 对 `2`。
- 反汇编证明的是 x86-64 目标上编译器会生成 `LOCK XADDQ`，不是「所有 CPU 架构都这样」；arm64 对应的是 `LDADDAL`/`LDAXR`/`STLXR` 一类指令，本次没有单独抓。
- 本节没有测真实跨核 MESI 计数与每字段伪共享；本机容器可见核数有限，`stale=0` 只能说明本次 litmus 没复现重排失败，不证明 Go 内存模型允许省略同步。

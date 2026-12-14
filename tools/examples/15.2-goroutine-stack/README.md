# 15.2 goroutine 与栈管理示例区

对应节：[15.2 goroutine 与栈管理：栈增长、状态迁移、逃逸判定](../../../v2/L0-运行时底座/15-语言运行时/15.2-goroutine与栈管理.md)。

三份独立实验，输入互不相同，正文已逐处标明：

1. **原理版**：纯 Go 整数账，演示连续栈翻倍、只复制已用字节、按指针数记账；不取时间、不用随机数。
2. **生产版**：真实 Go 运行时 + `net/http/pprof`，观测五个阻塞在 channel 上的 worker，验证 panic、栈溢出两条失败路径与 recover 可退。
3. **逃逸判定**：`go tool compile -m=1` 的真实判定回显，看同一个变量在栈上还是搬到堆上。

## 原理版

前置：本机 Go 1.27.1；远程复核 Go 1.24.5（linux/amd64）。

```sh
cd tools/examples/15.2-goroutine-stack/principle
GO111MODULE=off go run main.go | tee raw-local.txt
GO111MODULE=off go vet main.go
```

真实回显见 [principle/raw-local.txt](principle/raw-local.txt)、[principle/raw-remote.txt](principle/raw-remote.txt)，两端 `diff` 无输出。输入固定：旧容量 2048B、已用 1536B、3 个栈内指针、新帧 768B；扩容后复制 1536B，缩容时复制 768B。`rewrite=3` 是账本计数，真实运行时按栈图逐个修正指针。

## 生产版

前置：本机 Go 1.27.1 或远程 Go 1.24.5；端口 6060 空闲；curl 用 `--noproxy '*'` 绕开本机代理。

```sh
cd tools/examples/15.2-goroutine-stack/prod
bash run.sh
```

回显见 [prod/raw-local.txt](prod/raw-local.txt) 与 [prod/raw-remote.txt](prod/raw-remote.txt)，两端逐字一致。远程复核在 `root@189.24.91.75` 上完成，只新建 `/tmp/luban152-verify-20261214/` 下的目录并传源码，未删除任何远程内容；口令未用、未落盘，走公钥。重跑前确认 6060 端口空闲，脚本会构建二进制并留下 `*.log`。

读法：`before=5` 与 `state=[chan receive]` 说明 worker 停在等待态；`/stop` 后 `after=0`；无 recover 的 panic 与递归爆栈都得到 `exit=2`；同 goroutine 的 recover 得到 `recovered=boom` 与 `process alive=1`。

## 逃逸判定

前置：本机 Go 1.27.1 或远程 Go 1.24.5。

```sh
cd tools/examples/15.2-goroutine-stack/escape
bash inspect.sh
```

回显见 [escape/raw-local.txt](escape/raw-local.txt) 与 [escape/raw-remote.txt](escape/raw-remote.txt)，两端逐字一致，都只有一行 `L11:2: moved to heap: p`：`toHeap` 返回 `&p`，编译器把 p 搬到堆；`onStack` 只返回整数值，没有这行判定。

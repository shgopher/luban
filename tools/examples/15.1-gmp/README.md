# 15.1 GMP 调度模型 · 可复跑示例

对应书稿：[15.1 GMP 调度模型](../../v2/L0-运行时底座/15-语言运行时/15.1-GMP调度模型.md)。

## 环境（钉死版本）

| 端 | Go | Docker | 架构 |
|---|---|---|---|
| 本机 | go1.27.1 | 29.9.2 | darwin/arm64（宿主 8 逻辑 CPU）|
| 远程 189.24.91.75 | go1.24.5 | 29.10.2 | linux/amd64（宿主 1 逻辑 CPU）|

远程只新建 `/tmp/luban151-verify/` 与 `/tmp/luban151-verify/prod/` 下的源码 / 二进制；容器都是 `docker run --rm`，运行后自动消失。未删除远程任何内容。

## 原理版：教学版 P 队列调度器

```bash
cd tools/examples/15.1-gmp/principle
go run main.go          # 本机
go vet main.go
```

远程（go1.24.5）传同一份 `main.go` 后 `go run main.go`，核心七行输出逐字一致；远程 stdout 前后多两行 `go: warning: ignoring go.mod in system temp root /tmp`，来自 `/tmp` 根目录的环境，与程序无关。

- 本机真实回显：`raw/principle-local.txt`
- 远程真实回显：`raw/principle-remote.txt`

输入固定：`P0.runnext=1, P0.runq=[2 3 4]`、`P1.runnext=5, P1.runq=[6 7]`、全局队列 `[99]`、`tick=56`。教学版只实现了本地队列、全局队列（每 61 次 tick 检查）和「偷一半」；不模拟 netpoll、系统调用解绑与真实 `runnext` 特例。

## 生产版：真实 Go 运行时 + cgroup CPU 配额

交叉编译（在本机，静态二进制）：

```bash
cd tools/examples/15.1-gmp/prod
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/luban151-probe-arm64 probe.go
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/luban151-throttle-arm64 throttle.go
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/luban151-reset-arm64 reset.go
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/luban151-blocked-arm64 blocked.go
```

本机 2 核配额（宿主 8 核）：

```bash
docker run --rm --cpus=2 -e GODEBUG=schedtrace=200 -v /tmp:/app alpine:3.20 /app/luban151-probe-arm64
docker run --rm --cpus=2 -e GOMAXPROCS=8 -v /tmp:/app alpine:3.20 /app/luban151-throttle-arm64
docker run --rm --cpus=2 -e GODEBUG=containermaxprocs=0 -v /tmp:/app alpine:3.20 /app/luban151-throttle-arm64
docker run --rm --cpus=2 -e GOMAXPROCS=8 -v /tmp:/app alpine:3.20 /app/luban151-reset-arm64
docker run --rm --cpus=2 -e GODEBUG=schedtrace=200 -v /tmp:/app alpine:3.20 /app/luban151-blocked-arm64
docker run --rm --cpus=2 -e GOMAXPROCS=abc -v /tmp:/app alpine:3.20 /app/luban151-probe-arm64
docker run --rm --cpus=2 -e GOMAXPROCS=0 -v /tmp:/app alpine:3.20 /app/luban151-probe-arm64
```

- `raw/prod-local-auto.txt`：默认 → `gomaxprocs=2`，`cpu.max=200000 100000`，三条 `SCHED` 行。
- `raw/prod-local-throttle.txt`：显式 `GOMAXPROCS=8` → 9 个周期里 7 次被节流。
- `raw/prod-local-godebug-off.txt`：`GODEBUG=containermaxprocs=0` → 退回 8 个 P，10 个周期里 8 次被节流。
- `raw/prod-local-reset.txt`：显式 8 → `runtime.SetDefaultGOMAXPROCS()` → 回到 2（可退）。
- `raw/prod-local-blocked.txt`：200 个 G 全阻塞 → `idleprocs=2`、`progress=0`（P 闲不等于 CPU 闲）。
- `raw/prod-local-invalid-env.txt`：`GOMAXPROCS=abc` 与 `GOMAXPROCS=0` 都被忽略，回到默认 2（无效值不会让程序崩，但也不会生效）。

远程半核配额（宿主 1 核）：

```bash
# 远程编译 go1.24.5 版本
cd /tmp/luban151-verify/prod && CGO_ENABLED=0 go build -o probe124 probe.go && CGO_ENABLED=0 go build -o throttle124 throttle.go
docker run --rm --cpus=0.5 -v /tmp/luban151-verify/prod:/app alpine:3.20 /app/probe124
# 本机交叉编译的 go1.27.1 amd64 二进制已传到同一目录
docker run --rm --cpus=0.5 -v /tmp/luban151-verify/prod:/app alpine:3.20 /app/luban151-probe-amd64
docker run --rm --cpus=0.5 -e GOMAXPROCS=8 -v /tmp/luban151-verify/prod:/app alpine:3.20 /app/luban151-throttle-amd64
docker run --rm --cpus=0.5 -e GOMAXPROCS=8 -v /tmp/luban151-verify/prod:/app alpine:3.20 /app/luban151-reset-amd64
```

- `raw/prod-remote.txt`：go1.24.5 在半核配额下仍是 `gomaxprocs=1`（看不到 cgroup 自适应）；go1.27.1 在同样配额下也取整到 1；显式设 8 后 11 个周期里 7 次被节流；`SetDefaultGOMAXPROCS()` 回到 1。

## 数值浮动说明

- `SCHED` 行的 `threads`、`spinningthreads`、`schedticks=[...]` 每次运行会漂；书稿只引用稳定的 `gomaxprocs` 与 `idleprocs`。
- `cpu.stat` 的 `nr_periods` / `nr_throttled` / `throttled_usec` 随宿主机负载浮动；书稿引用的是本机 / 远程当次真实值，不把它当常量背。
- 原理版输出完全确定（固定输入、固定顺序、无时间 / 随机数），两端逐字一致。

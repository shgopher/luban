# 15.10-modern-go：版本门控、并发必查、测量先行、Skill 工序

[15.10 给新时代的 Go 编程](../../../v2/L0-运行时底座/15-语言运行时/15.10-给新时代的Go编程.md) 的配套代码。

```bash
cd tools/examples/15.10-modern-go
go run .                       # 现代写法串烧：Cut / Join / slices / range n / WaitGroup.Go
go test ./...                  # 表驱动测试；Go 1.27 会顺带跑 stdversion
cd principle && go run .       # 三道门判定器：版本、并发、测量（两端逐字一致）
cd .. && go run ./leakdemo     # 故意泄漏 goroutine，用 goroutineleak profile 抓出来
cd migration                   # 版本门控实验：go.mod 声明 go 1.21.0
go fix -diff ./...             # 无输出：rangeint 被门控挡住
go mod edit -go=1.27.1
go fix -diff ./...             # 这时才给出 for i := range 10 的 diff
go mod edit -go=1.21.0         # 复跑完必须改回
go test -tags demo_toonew ./... # 用 1.27 的 strings.CutLast，编译期报版本不符
```

环境：本机 Go 1.27.1 / Apple M1 / macOS 15.6；远程 Go 1.24.5 / linux amd64。生产闭环脚本 `prod/run.sh local` 与 `prod/run.sh remote` 的原始回显分别在 `prod/raw-prod.txt`、`prod/raw-prod-remote.txt`。远程只在 `/tmp/luban1510-verify-20261214/` 新建目录与文件，未删除任何内容；用户提供的口令未使用、未落盘，走公钥 BatchMode。

## 一、现代写法串烧（`go run .`）

```text
invalid c-3: amount 0: must be > 0
valid=[a-1 b-2] total=350 bad=2
contains b-2: true
cheapest: a-1 100
workers done: 3
init once
```

覆盖的版本点：`strings.Cut` 1.18、`errors.Join` 1.20、`atomic.Int64` 1.19、`slices.Contains` / `slices.MinFunc` / `sync.OnceFunc` 1.21、`for range 3` 1.22、`WaitGroup.Go` 1.25。

## 二、三道门判定器（`principle/main.go`）

只用标准库、不取时间、不用随机数，本机与远程回显逐字一致（两端 raw 的 sha1 都是 `19ce01bdf59e5450b6b8f2006eb1548e777d0413`）：

```text
=== 版本门控 ===
strings.CutLast → 挡住：声明 go1.21，API 要 go1.27（先改合同，再改代码）
errors.AsType → 放行：声明 go1.27，API 要 go1.26
wg.Go → 挡住：声明 go1.21，API 要 go1.25（先改合同，再改代码）
=== 并发五必查 ===
数据竞争 → go test -race
锁顺序 → 人工画锁依赖图
锁重入 → 人工查持锁调用
复制 sync 原语 → go vet copylocks
goroutine 泄漏 → goroutineleak profile（有盲区）
=== 性能决策 ===
没跑 benchmark → 不表态；跑了 -benchmem -count=3 → 才选
```

版本事实已核对官方 release notes：`errors.AsType` 是 Go **1.26** 新增（返回目标指针与是否成功两个值），不是 1.27；`strings.CutLast` 才是 1.27；`WaitGroup.Go` 与 `testing/synctest` 正式可用是 1.25；`new(expr)` 是 1.26；`goroutineleak` 1.26 实验、1.27 GA。

## 三、版本门控（`migration/`）

同一个三段式 `for`，`go.mod` 写 `go 1.21.0` 时 `go fix` 不动它；改成 `1.27.1` 后才给出：

```diff
--- .../migration/main.go (old)
+++ .../migration/main.go (new)
@@ -4,7 +4,7 @@
 func main() {
 	total := 0
-	for i := 0; i < 10; i++ {
+	for i := range 10 {
 		total += i
 	}
 	fmt.Println(total)
```

`go fix` 打印绝对路径，下面按目录缩写；diff 内容原样。`toonew.go` 用 `//go:build demo_toonew` 隔离，加标签时编译期报：

```console
$ go test -tags demo_toonew ./...
./toonew.go:10:20: strings.CutLast requires go1.27 or later (file is go1.21)
FAIL	github.com/shgopher/luban/tools/examples/15.10-modern-go/migration [build failed]
```

## 四、并发失败路径与泄漏 profile

`go vet ./prod/copylock` 真报错：`prod/copylock/main.go:15:9: inc passes lock by value: ...counter contains sync.Mutex`；`go run -race ./prod/race` 真报错：`WARNING: DATA RACE` / `Found 1 data race(s)`。两处是故意留在示例区的反例，不是生产代码。

`go run ./leakdemo` 抓到的稳定部分：

```text
=== goroutineleak ===
goroutineleak profile: total 1
#	0x... main.leak.func1+0x27 .../leakdemo/main.go:15
```

栈地址与绝对路径每次运行都变；`total 1` 与函数名稳定。`ch` 是局部变量，函数返回后不可达；检测依赖 GC 的可达性分析，所以先 `runtime.GC()`。盲区：原语被全局变量或可运行 goroutine 的局部变量持有时检测不到。

## 五、两端对照（`prod/run.sh`）

| 检查项 | 本机 Go 1.27.1 / darwin arm64 | 远程 Go 1.24.5 / linux amd64 |
|---|---|---|
| 判定器 | 12 行回显，sha1 `19ce01bd…` | 同样 12 行，sha1 相同 |
| 现代写法串烧 | 全部输出 | `go.mod requires go >= 1.27.1 (running go 1.24.5; GOTOOLCHAIN=local)` |
| `goroutineleak` | `total 1` 与 `main.leak.func1` | 当前 Go 版本没有这个 profile |
| `WaitGroup.Go` | `workers done: 3` | `wg.Go undefined` |

远程对照必须加 `GOTOOLCHAIN=local`，否则会自动下载 go.mod 要求的工具链，版本失败路径消失。`go test ./...` 退出码 0 而 `go vet ./...` 退出码 1：默认的 go test vet 子集没抓到 copylocks，这正是单独列一步 vet 的理由。

## 浮动说明

- 性能数字来自 `tools/examples/15.6-concurrency`，M1 / Go 1.27.1 / `-count=3` 中位数；换机器要重跑，别背绝对值。
- `gofmt -l .` 无输出时表示格式干净；`go test` 显示 `(cached)` 表示命中缓存。
- Skill 安装命令摘自[《AI 时代的软件工程》第 24 章](https://se.rpcx.io/24.html)，本机未执行，缺 `npx` 与网络条件；作者 eval 的 98% / 56% 只作方向性参考。
- 抬版本做实验后必须 `go mod edit -go=1.21.0` 改回；Go 1.26 上的 `GOEXPERIMENT=goroutineleakprofile` 在 1.27 已删除，要同步从构建脚本移除。

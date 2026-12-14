# 15.3-alloc：栈/堆、预分配与字符串拼接的分配账

[15.3 内存分配与逃逸分析](../../../v2/L0-运行时底座/15-语言运行时/15.3-内存分配与逃逸分析.md) 的配套示例。三个目录都能独立跑：

- `principle/`：34 行 Go 程序，`go run` 直接打印六笔 allocs/op。
- `escape/`：编译器视角，`go build -gcflags='-m=2'` 看变量为什么去堆上。
- `prod/`：一台 Linux 服务器上的 HTTP 服务，用 `runtime/metrics` 与 `pprof` 看真实分配热点。

## 1. 原理版

```bash
cd tools/examples/15.3-alloc/principle
sh run.sh
```

环境：Go 1.27.1、Apple M1（8 核）、macOS 15.6。真实回显见 `principle/raw.txt`：

```text
Value           0 allocs/op
Pointer         1 allocs/op
Prealloc        2 allocs/op
Grow           13 allocs/op
Sprintf         2 allocs/op
AppendInt       2 allocs/op
```

读法：`//go:noinline` 关掉内联，避免编译器把整个函数抹掉；`sink` 是包级 `any`，故意让结果活到函数外。返回值留在栈上，返回指针要明确搬到堆上；`[]byte` 预分配把 13 次扩容降到 2 次；`strconv.AppendInt` 避开 `fmt.Sprintf` 的格式解析与反射装箱。

## 2. 逃逸判定

```bash
cd tools/examples/15.3-alloc/escape
go build -gcflags='-m=2' -o /dev/null main.go 2>&1 | grep -E 'escapes|leaking param'
```

真实回显见 `escape/raw.txt`。关键三行是：

```text
./main.go:8:12: p does not escape
./main.go:11:29: &Point{...} escapes to heap
./main.go:25:2: b escapes to heap in main:
```

`DB.Find(dest any)` 是一个不可内联的桩，模拟 GORM 这类库把目标指针交给接口方法、由库在以后填数据的情形；真实 GORM 的逃逸细节以你项目里的 `-gcflags=-m=2` 输出为准。

## 3. 基准（同一台 M1，2026-12-14 复跑）

```bash
cd tools/examples/15.3-alloc
go test -run '^$' -bench . -benchmem -benchtime=300ms -count=3
```

取六项各三次的中位数（ns/op 会漂，allocs/op 与 B/op 稳定）：

| 基准 | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| `PointValue` | 0.33 | 0 | 0 |
| `PointPointer` | 6.24 | 16 | 1 |
| `SlicePrealloc` | 1149 | 8216 | 2 |
| `SliceGrow` | 2902 | 25232 | 13 |
| `Sprintf` | 95.91 | 48 | 3 |
| `AppendInt` | 36.15 | 31 | 2 |

注意：`principle/main.go` 里 `Sprintf` 是 2 allocs/op，benchmark 里是 3——两处参数不同（常量对变量），不要当成同一组数字。

## 4. 生产版（远程 Linux）

环境：Go 1.24.5 linux/amd64、Linux 6.8.0-48-generic x86_64、1 vCPU。服务监听 `127.0.0.1:18080`。

```bash
cd tools/examples/15.3-alloc/prod
go build -o server main.go
./server -addr 127.0.0.1:18080 &
curl --noproxy '*' 'http://127.0.0.1:18080/alloc?mode=slow&n=2000'
curl --noproxy '*' 'http://127.0.0.1:18080/alloc?mode=fast&n=2000'
curl --noproxy '*' 'http://127.0.0.1:18080/metrics'
curl --noproxy '*' -o heap.pprof 'http://127.0.0.1:18080/debug/pprof/heap?gc=1'
go tool pprof -top -alloc_space ./server heap.pprof
go tool pprof -top -inuse_space ./server heap.pprof
```

完整回显见 `prod/remote-raw.txt`。100 次慢路径比 100 次快路径多分配约 2.94 MB（9.74 MB → 6.80 MB）；`-alloc_space` 把 `main.slow` 和 `fmt.Sprintf` 排在前面，而 `-inuse_space` 是 0——短命对象不会留在存活快照里。

## 浮动说明

- 绝对 ns/op 随机器与负载漂 ±10–20%；比值与 B/op、allocs/op 更稳。
- `GOMEMLIMIT=16MiB` 下的 gctrace 行数与时间间隔随机器负载变化，关键是「GC 次数多但存活堆为 0」这个组合。
- 远程证据只创建文件，不删除服务器上的任何内容；复跑请换端口或新的输出目录。

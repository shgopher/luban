# 0.11-principles：原则、SOLID、嵌入与 mock 成本的最小实测

[0.11 原则优先于模式](../../../v2/内功/0-内功/0.11-原则优先于模式.md) 的配套代码。

正文里的每个数字都来自这个目录：标准库接口扫描、mock 行数、11 方法接口的编译错误、嵌入的三个坑、里氏替换的 panic、DbC 的不变式测试。

## 文件

| 路径 | 内容 |
|---|---|
| `ifacescan/main.go` | 扫描 `$GOROOT/src`，统计接口方法数分布 |
| `mockbig/` | 实现方定义的 10 方法 `OrderRepo` + 3 个 fake |
| `mocksmall/` | 消费方声明的 1 方法 `OrderGetter` + 3 个 fake |
| `broken/mockbig11/` | 给大接口加第 11 个方法后的 3 条编译错误（独立 module） |
| `embed/unexpected/main.go` | 嵌入 `bytes.Buffer` 后意外实现 `io.Writer` |
| `broken/ambiguity/` | 两个嵌入类型都有 `Name()` 的编译错误（独立 module） |
| `broken/copylock/` | 嵌入 `sync.Mutex` 后 `go vet` 的 copylocks 错误（独立 module） |
| `lsp/main.go` | `(nil, nil)` 收窄契约导致调用方 panic |
| `dbc/` | 契约式设计：构造函数守门 + 不变式测试 |

## 跑法

```bash
cd tools/examples/0.11-principles
export GOCACHE=$(pwd)/.cache

go run ./ifacescan
wc -l mockbig/orderrepo.go mockbig/fake1.go mockbig/fake2.go mockbig/fake3.go \
      mocksmall/ordergetter.go mocksmall/fake1.go mocksmall/fake2.go mocksmall/fake3.go
go run ./embed/unexpected
go run ./lsp
go test ./dbc
go build ./...

# 三个反例是独立 module，父级 go build ./... 不会碰它们
(cd broken/ambiguity && GOCACHE=$(pwd)/.cache go run .)
(cd broken/copylock && GOCACHE=$(pwd)/.cache go vet ./...)
(cd broken/mockbig11 && GOCACHE=$(pwd)/.cache go build ./...)
```

如果 `go test` 报 `operation not permitted`，是 `GOCACHE` 被沙箱拦了；用上面的 `export GOCACHE=$(pwd)/.cache`。

## 本次实测输出

### 1. 标准库接口扫描

`go run ./ifacescan`（go1.27.1 darwin/arm64）：

```text
接口声明 448 个，可静态计数 298 个，含嵌入接口 150 个
  0 个方法：  4 个（  1.3%）
  1 个方法：157 个（ 52.7%）
  2 个方法： 53 个（ 17.8%）
  3 个方法： 27 个（  9.1%）
  >3 个方法： 57 个（ 19.1%）
单方法接口占比 52.7%，中位数 1 个方法
```

### 2. mock 行数

`wc -l`：

```text
19 mockbig/orderrepo.go
39 mockbig/fake1.go
39 mockbig/fake2.go
39 mockbig/fake3.go
10 mocksmall/ordergetter.go
11 mocksmall/fake1.go
11 mocksmall/fake2.go
11 mocksmall/fake3.go
```

大接口：19 行接口 + 3 × 39 = 136 行；其中 9 个方法 × 3 行 = 27 行是 `return nil` 噪音，27 / 39 ≈ 69%。

小接口：10 行接口 + 3 × 11 = 43 行。

### 3. 给大接口加第 11 个方法

`cd broken/mockbig11 && go build ./...`：

```text
./fake1.go:8:19: cannot use (*Fake1)(nil) (value of type *Fake1) as OrderRepo value in variable declaration: *Fake1 does not implement OrderRepo (missing method Purge)
./fake2.go:8:19: cannot use (*Fake2)(nil) (value of type *Fake2) as OrderRepo value in variable declaration: *Fake2 does not implement OrderRepo (missing method Purge)
./fake3.go:8:19: cannot use (*Fake3)(nil) (value of type *Fake3) as OrderRepo value in variable declaration: *Fake3 does not implement OrderRepo (missing method Purge)
```

### 4. 嵌入的三个坑

`go run ./embed/unexpected`：

```text
会话内部缓冲区被写入："audit: login\n"
```

`cd broken/ambiguity && go run .`：

```text
./main.go:20:16: ambiguous selector s.Name
```

`cd broken/copylock && go vet ./...`：

```text
main.go:18:8: assignment copies lock value to c2: example.com/copylock.Counter
```

### 5. 里氏替换

`go run ./lsp`（只截第一行）：

```text
panic: runtime error: invalid memory address or nil pointer dereference
```

### 6. DbC 测试

`go test ./dbc`（一次运行）：

```text
ok  	example.com/principles/dbc	0.401s
```

## 会漂的数

- 接口扫描的数量随 Go 版本变：本机是 go1.27.1，换版本时 448 / 298 / 150 和百分比都可能变；**「单方法接口占多数」的形状不会变**。
- `go test ./dbc` 的耗时是浮动的；只看 `ok`。
- `panic` 的栈帧和地址每次不同；只看第一行。
- `wc -l` 是文件当前行数；改 fake 的实现会变，结论「大接口 fake 更贵」不变。

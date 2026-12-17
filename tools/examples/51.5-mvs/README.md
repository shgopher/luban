# 51.5 示例区：MVS 与可复现构建（真实 Go 工具链）

对应节：[51.5 依赖治理：MVS 与可复现构建](../../../../v2/L5-工程效能/51-版本与协作/51.5-依赖治理.md)

## 这套示例证明什么

不用 Python 模拟版本选择，而是搭一个**真实的 Go module 文件代理**，让 Go 工具链自己跑 MVS，采集真实回显：

1. `mkproxy.go` 生成 `proxy/`：a/b/c/d 四个模块，a@1.2.0 要 c@1.3.0、b@1.1.0 要 c@1.4.0、b@1.2.0 要 c@1.5.0，c 各版本都要 d@1.0.0。
2. `app/` 同时 require a@1.2.0、b@1.1.0，`go mod tidy` 后 c 被选中 **1.4.0**（取所有要求的最大值）。
3. `go get example.com/b@v1.2.0` 后，c 被连带升到 **1.5.0**（影响面是传递闭包）。
4. 三条失败路径 + 可复现构建的真实回显见 `raw/`。

## 跑法

前置：Go 1.21+（本次用远程 Ubuntu 24.04.1 / Go 1.24.5 与远程 Docker golang:1.24-alpine / Go 1.24.13）。

```bash
cd tools/examples/51.5-mvs
go run mkproxy.go                # 生成 proxy/
cd app
export GOPROXY="file://$(cd .. && pwd)/proxy" GOSUMDB=off
go mod tidy
go list -m all                   # c v1.4.0
go mod graph                     # a→c@1.3.0, b→c@1.4.0
go get example.com/b@v1.2.0      # c 连带升到 v1.5.0
```

## 真实输出（raw/）

| 文件 | 内容 |
|---|---|
| `01-mvs-go124-native.txt` | 远程原生 Go 1.24.5：MVS 选中 c@1.4.0 + go.mod/go.sum + build |
| `02-upgrade-cascade.txt` | 升级 b 连带升级 c 的真实回显 |
| `03-fail-goproxy-off.txt` | GOPROXY=off + 空 cache：`module lookup disabled by GOPROXY=off` |
| `04-fail-checksum.txt` | go.sum 篡改：`SECURITY ERROR ... checksum mismatch` |
| `05-gosumdb-private.txt` | GOSUMDB 对私有域 404；GOPRIVATE 同时设 GONOPROXY/GONOSUMDB |
| `06-reproducible.txt` | 两个空 cache 装出同一棵树，sha1 `a842f065…` 一致 |
| `07-docker-crosscheck.txt` | 远程 Docker golang:1.24-alpine 交叉验证，结果与原生逐字一致 |

## 浮动说明

- `go.sum` 的哈希由 `mkproxy.go` 生成的 zip 内容决定；只要 `mkproxy.go` 不变，哈希固定（已在上面 raw 中固定）。若改了模块内容，`go mod tidy` 会重写 go.sum，属预期。
- `go version` 随环境变（宿主 1.24.5、容器 1.24.13）；MVS 选择结果与 Go 1.21+ 无关，三端一致。
- 原始输出在 `raw/`；正文只留结论与关键几行。容器用 `--rm`，跑完即删；远程只创建 `/root/luban515-20261216/`，未删任何既有内容。

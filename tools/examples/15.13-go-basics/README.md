# 15.13 Go 应用篇之 Go 语言与工具链基础示例

对应正文：[15.13 Go 应用篇之 Go 语言与工具链基础](../../../v2/L0-运行时底座/15-语言运行时/15.13-Go应用篇之Go语言与工具链基础.md)

## 跑法

```bash
cd tools/examples/15.13-go-basics
go run .
go test ./...
go test -run=^$ -bench=. -benchtime=100x
go test -run=^$ -fuzz=FuzzNormalize -fuzztime=1x
GOOS=linux GOARCH=amd64 go build -o /tmp/gobasics-linux .
file /tmp/gobasics-linux
```

环境：Go 1.27.1 / darwin arm64。

## 真实输出

见 `raw-operations.log`（主流程）、`raw-failures.log`（跨平台二进制执行失败与错误构建标签）、`raw-version-failure.log`（go.mod 版本门）。

基准的 `ns/op` 与测试耗时每次会漂；判据是 `PASS` 与 `ok`。`-tags linux` 的报错会先炸标准库，正文实际引用的是 `cannot execute binary file` 与版本门两条失败路径。

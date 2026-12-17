# 87.3 Go + WASM 原理示例

构建并运行（Go 1.27.1，Node 26）：

```bash
GOOS=js GOARCH=wasm go build -o main.wasm .
GOROOT=$(go env GOROOT) node run.mjs
```

真实输出：

```text
goAdd(2,3) = 5
goEcho('wasm') = echo:wasm
```

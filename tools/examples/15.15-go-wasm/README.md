# 15.15 Go 应用篇之 Go 与 WASM 完整链路示例

对应正文：[15.15 Go 应用篇之 Go 与 WASM 完整链路](../../../v2/L0-运行时底座/15-语言运行时/15.15-Go应用篇之Go与WASM完整链路.md)

## 目录

- `principle/`：`GOOS=js GOARCH=wasm` + `syscall/js` 导出 `goAdd/goEcho`，用 Node 加载 Go 自带 `wasm_exec.js` 验证。
- `wazero/guest/`：`GOOS=wasip1 GOARCH=wasm` 的 Go 程序，打印参数、环境变量与平方。
- `wazero/host/`：wazero v1.12.0 宿主，加载 guest.wasm 并传入参数与环境变量。

## 跑法

```bash
cd tools/examples/15.15-go-wasm/principle
GOOS=js GOARCH=wasm go build -o main.wasm .
GOROOT=$(go env GOROOT) node run.mjs

cd ../wazero/guest
GOOS=wasip1 GOARCH=wasm go build -o guest.wasm .
ls -l guest.wasm
cd ../host
go run . ../guest/guest.wasm
SKIP_WASI=1 go run . ../guest/guest.wasm
```

环境：Go 1.27.1 / darwin arm64、Node v26.10.0、wazero v1.12.0。`.wasm` 二进制不入库，按上面命令重新生成。

## 真实输出

- `principle/raw-run.log`：`goAdd(2,3) = 5`、`goEcho('wasm') = echo:wasm`。
- `raw-wazero.log`：`args=[42] greeting=hello wasi square=1764`、`wazero done`，以及跳过 WASI 时的 `module[wasi_snapshot_preview1] not instantiated`。
- `raw-failures.log`：直接实例化缺少 import 对象时的失败信息。
- 体积：`main.wasm` 2,021,777 B；`guest.wasm` 2,524,313 B；`-ldflags='-s -w'` 2,479,298 B。

未验证：真实浏览器 DOM 事件、TinyGo（本机未安装）、WASI 文件/网络/多线程。

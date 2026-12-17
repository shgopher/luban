# 15.14 Go 应用篇之 Go Web 完整链路示例

对应正文：[15.14 Go 应用篇之 Go Web 完整链路](../../../v2/L0-运行时底座/15-语言运行时/15.14-Go应用篇之GoWeb完整链路.md)

## 目录

- `principle/`：Go 标准库 `net/http` + 中间件 + context 超时的最小程序。
- `prod/`：Go 1.27.1、GORM v1.31.2、GORM SQLite v1.6.0、`github.com/coder/websocket` v1.8.16 的真实服务与 `httptest` 测试。

## 跑法

```bash
cd tools/examples/15.14-go-web/principle
go run .

cd ../prod
go mod tidy
go test -v ./...
go build -o /tmp/webprod .
TMPD=$(mktemp -d)
APP_ADDR=127.0.0.1:18087 APP_DB=$TMPD/app.db APP_UPLOAD_DIR=$TMPD/uploads /tmp/webprod &
# 用 curl 登录、下单、上传、SSE、pprof；停止：
kill -TERM %1
```

## 真实输出

- `raw-principle.log`：`/hello` 返回 200，`/slow` 返回 504。
- `prod/raw-prod.log`：健康检查、401、登录、订单幂等、统计、非法 JSON 400、上传、SSE、pprof 与 `shutdown complete` 日志。

SQLite 驱动需要 CGO 与系统 C 编译器（macOS 上为 Apple clang）。POST 非法 JSON 时 macOS 的 curl 可能打印一条系统 plist 警告，已从日志中剔除，不影响接口返回 400 的结论。

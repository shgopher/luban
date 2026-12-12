# 40.6-error-handling：把「意外」和「常态」分开

对应 [40.6 错误处理](../../../v2/L3-质量属性/40-可维护性/40.6-错误处理.md)。两层演示各占一个目录，互不依赖：

- `principle/main.go`：原理版，不装任何组件，`go run ./principle` 直接跑。四个输入对应四种处理结论，手算与输出逐字对得上。
- `production/main.go`：生产版，真实 `net/http` 服务 + 边界 `recover` 中间件 + `errors.Is/As` 分类，`go run ./production` 起服务，curl 验四条路径。

## 前置与复跑

Go 1.21+，本机实测 `go1.27.1 darwin/arm64`。在模块根目录执行：

```bash
cd tools/examples/40.6-error-handling
go run ./principle                 # 原理版
go run ./production                # 生产版：监听 127.0.0.1:18080，Ctrl-C 退出
```

生产版另开终端验证（本机 curl 一律带 `--noproxy '*'`，避免代理干扰）：

```bash
curl -s -i --noproxy '*' 'http://127.0.0.1:18080/order?id='
curl -s -i --noproxy '*' 'http://127.0.0.1:18080/order?id=9527'
curl -s -i --noproxy '*' 'http://127.0.0.1:18080/order?id=9999'
curl -s -i --noproxy '*' 'http://127.0.0.1:18080/order?id=bug'
```

## 真实输出

原理版（`go run ./principle`）：

```text
id=""     -> 400 invalid id
id="9527" -> 200 order-9527
id="9999" -> 404 not found
id="bug"  -> 500 unexpected:db connection is nil
```

生产版四条路径（本次实测）：

```text
id=      → HTTP/1.1 400 Bad Request
id=9527  → HTTP/1.1 200 OK
id=9999  → HTTP/1.1 404 Not Found
id=bug   → HTTP/1.1 500 Internal Server Error

服务日志：
2026/12/13 04:00:39 listening 127.0.0.1:18080
2026/12/13 04:00:40 ALERT panic path=/order err=db connection is nil
```

panic 之后再请求 `id=9527` 仍返回 200，说明边界 `recover` 兜住后服务没有退出。完整回显见 `raw.txt`。

## 浮动说明

- 状态码和分类结论是确定的，不随机器浮动。
- 时间戳、Date 头、`ns/op` 会变。benchmark 的五次区间见相邻示例区 `../40.6-errbench/README.md`。
- 端口 18080 被占用时改 `production/main.go` 里的 `addr`，并同步改上面的 curl 地址。

## 可退

上线后若 `default` 分支误判导致 500 猛涨，临时把 `panic(err)` 换成 `http.Error(w, "service unavailable", http.StatusServiceUnavailable)` 降级；恢复条件是确认该类错误确属常态并给它确定状态码，之后删除降级分支、补上分类。

# 40.7 错误码体系：可运行示例

对应章节：[40.7 错误码体系](../../../v2/L3-质量属性/40-可维护性/40.7-错误码体系.md)。

**环境**：Go 1.27.1 / macOS arm64（本机实测，2026-12-13）。无外部依赖，不需要数据库、Redis 或网络。

## 跑法

```bash
cd tools/examples/40.7-error-code-contract
go run ./principle          # 原理版：四层错误链 + %w/%v 对照，纯打印
go test -count=1 -v ./code  # 生产版：错误契约 + net/http 边界渲染
```

## 真实回显

`go run ./principle`：

```text
handler 看到的错误串: GET /user/42: query user id=42: NotFound.UserNotFound
errors.As 取回: code=404 reason=NotFound.UserNotFound
边界渲染: HTTP 404 + {reason:"NotFound.UserNotFound", message:"User not found."}
换成 %v 后: code=500 reason=InternalError
```

`go test -count=1 -v ./code`：

```text
=== RUN   TestContract
=== RUN   TestContract/直接返回业务错误
=== RUN   TestContract/包装后仍是_404
=== RUN   TestContract/未鉴权
=== RUN   TestContract/未知错误不外泄内部信息
--- PASS: TestContract (0.00s)
    --- PASS: TestContract/直接返回业务错误 (0.00s)
    --- PASS: TestContract/包装后仍是_404 (0.00s)
    --- PASS: TestContract/未鉴权 (0.00s)
    --- PASS: TestContract/未知错误不外泄内部信息 (0.00s)
=== RUN   TestReasonStability
--- PASS: TestReasonStability (0.00s)
=== RUN   TestWrapDepth
--- PASS: TestWrapDepth (0.00s)
=== RUN   TestBoundaryRender
=== RUN   TestBoundaryRender/包装两层的业务错误
=== RUN   TestBoundaryRender/未知错误兜底
--- PASS: TestBoundaryRender (0.00s)
    --- PASS: TestBoundaryRender/包装两层的业务错误 (0.00s)
    --- PASS: TestBoundaryRender/未知错误兜底 (0.00s)
PASS
ok  	errcodeverify/code	0.222s
```

原始回显见 `raw/principle-2026-12-13.txt` 与 `raw/go-test-2026-12-13.txt`。

## 两层演示

| 层 | 目录 | 回答什么 | 独立跑 |
|---|---|---|---|
| 原理版 | `principle/main.go` | `%w` 怎么把 `*ErrorX` 带过四层，`%v` 为什么断链 | `go run ./principle` |
| 生产版 | `code/` | 错误契约 + `net/http` 边界只渲染一次，用 `httptest` 验状态码与响应体 | `go test -count=1 -v ./code` |

两个目录各自完整、可直接复制：原理版不依赖生产版，生产版不依赖原理版。

## 一个必须保留的细节

`ErrorX` 上有 `func (e *ErrorX) Error() string { return e.Reason }`。少了这一行，`*ErrorX` 就不是 `error` 接口，测试连编译都过不了——旧稿正是漏了这行却写了「真实运行结果」。

## 浮动说明

- `go test` 末尾的耗时（本次 `0.222s`）随机器浮动，判据是 `PASS` 与四个测试的断言，不是这个数字。
- `raw/` 保留完整回显；正文只引用结论行，不复制机器信息。

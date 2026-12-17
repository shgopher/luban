# 15.16 可观测接入演示：prometheus/client_golang 与 otelhttp/traceparent

对应正文：[15.16 Go 应用篇之 Go 工程化](../../../../v2/L0-运行时底座/15-语言运行时/15.16-Go应用篇之Go工程化.md)

## 跑法

```bash
cd tools/examples/15.16-go-engineering/observability-demo
go run .
```

依赖版本钉在 `go.mod`：`github.com/prometheus/client_golang v1.23.2`、`go.opentelemetry.io/otel v1.48.0`、`go.opentelemetry.io/otel/sdk v1.48.0`、`go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.73.0`。

示例用 `prometheus.NewRegistry` 注册 `http_requests_total`（CounterVec，标签 `route/method/status`）和 `http_request_duration_seconds`（HistogramVec，标签相同），通过 `promhttp.HandlerFor` 输出文本格式；请求 `GET /hello/gopher` 带上游 `traceparent=00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01`，`otelhttp.NewHandler` 提取并创建服务端 span，处理器里用 `otelhttp.NewTransport` 访问下游，把同一个 trace 的 `traceparent` 继续注入给下游；另请求一个不存在的路径 `GET /missing` 验证 `status="404"` 标签。

真实输出见 `raw.log`（Go 1.27.1 上验证）：下游收到的 `traceparent` 以 `00-4bf92f3577b34da6a3ce929d0e0e4736-` 开头，导出的服务端 span `GET /hello/{name}` 的 `trace_id` 与上游一致、`parent_span_id=00f067aa0ba902b7`；`http_requests_total{method="GET",route="/hello/{name}",status="200"} 1` 与 `{route="unmatched",status="404"} 1` 同时出现，耗时 Histogram 有 `_bucket`、`_sum`、`_count`。本示例使用内存导出器验证 span 生成与传播，未接真实 OTLP collector。

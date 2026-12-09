# 50.9-otel：API / SDK 解耦、双写迁移、属性名映射（实验包）

[50.9 OpenTelemetry 标准：四层契约、双写迁移](../../../v2/L4-组件与技术/50-可观测性/50.9-OpenTelemetry标准.md) 的配套代码与真实组件实验。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `library/charge.go` | 原理层“库”侧：只 `import` API，从全局 Provider 取 Tracer | ✅ 实跑 |
| `main.go` | 原理层“应用”侧：`-sdk=off\|mem\|otlp` 三种装配，业务代码完全一样 | ✅ 实跑 |
| `legacy/main.go` | 模拟迁移前的老埋点：还在用旧属性名 `http.method` / `http.status_code` | ✅ 实跑 |
| `configs/otel/dualwrite.yaml` | Collector 0.121.0：双写（旧 + 新两个 exporter）+ `transform` 属性名映射 | ✅ `validate` + 实跑 |
| `configs/otel/rollback.yaml` | 回滚配置：只留旧后端 | ✅ `validate` |
| `configs/otel/one-dead.yaml` | 失败路径一：双写里一个后端挂了 | ✅ `validate` + 实跑 |
| `configs/otel/typo.yaml` | 失败路径二：配置字段拼错，`validate` 当场拦下 | ✅ `validate` 失败（预期） |
| `scripts/run-dualwrite.sh` | 起 Collector、跑两种埋点、取回两个后端的数据 | ✅ 实跑 |

## 依赖

- Go 1.27（`go.mod` 钉 `otel` 1.48.0、`otelhttp` 0.73.0）
- Docker 29.9 + `otel/opentelemetry-collector-contrib:0.121.0`

模块缓存若不在默认位置，先设 `GOMODCACHE` / `GOCACHE` 到可写目录再跑。

## 1. 原理层：同一个库，三种命运

```bash
cd tools/examples/50.9-otel
go run . -sdk=off      # 不装 SDK：探针 span 的 IsRecording()=false
go run . -sdk=mem      # 装 SDK，导出到内存：3 条 span
go run . -sdk=otlp     # 装 SDK，OTLP → 127.0.0.1:4318（Collector 未启动）
```

真实输出：

```text
$ go run . -sdk=off
SDK：未安装 —— 探针 span 的 IsRecording()=false，tracer 是 no-op
业务调用 3 次，全部返回 nil —— 观测出问题不阻塞业务

$ go run . -sdk=mem
SDK：已安装 —— 导出器 = 内存（代表任意一个后端）
业务调用 3 次，全部返回 nil —— 观测出问题不阻塞业务
导出器收到 span：3 条
  name=charge  order.id=A-1001  service.name=order
  name=charge  order.id=A-1002  service.name=order
  name=charge  order.id=A-1003  service.name=order

$ go run . -sdk=otlp
SDK：已安装 —— 导出器 = OTLP/HTTP → 127.0.0.1:4318
业务调用 3 次，全部返回 nil —— 观测出问题不阻塞业务
观测导出失败（业务不受影响）：traces export: retry-able request failure: Post "http://127.0.0.1:4318/v1/traces": dial tcp 127.0.0.1:4318: connect: connection refused
$ echo $?
0
```

`-sdk` 的三个取值下，`library/charge.go` 一行没改；导出失败时业务仍返回 `nil`、退出码仍为 0。

库侧只依赖 API，可以直接查：

```bash
go list -f '{{join .Imports "\n"}}' ./library
```

```text
context
go.opentelemetry.io/otel
go.opentelemetry.io/otel/attribute
```

## 2. 生产层：双写迁移 + 属性名映射

```bash
bash scripts/run-dualwrite.sh
```

```text
== 1) 新埋点（OTel SDK，新属性名）==
SDK：已安装 —— 导出器 = OTLP/HTTP → 127.0.0.1:4318
业务调用 3 次，全部返回 nil —— 观测出问题不阻塞业务

== 2) 老埋点（旧属性名 http.method）==
老埋点已发送：http.method=POST, http.status_code=200

== 3) 等 batch 刷盘（timeout 2s）==
legacy.jsonl 行数: 2
new.jsonl    行数: 2
```

两个文件各 2 行 = 两次导出请求（`file` exporter 每次请求追加一行 JSON 数组）。逐条拆开：

```text
== legacy.jsonl
  service=order        span=charge          attrs={'order.id': 'A-1001'}
  service=order        span=charge          attrs={'order.id': 'A-1002'}
  service=order        span=charge          attrs={'order.id': 'A-1003'}
  service=order-legacy span=POST /checkout  attrs={'http.request.method': 'POST', 'http.response.status_code': '200'}
== new.jsonl
  （与 legacy.jsonl 完全一致）
```

老埋点发的是 `http.method` / `http.status_code`，落地时已被 `transform` 改写成新规范。两个文件一致，因为 `transform` 在 fan-out 之前、是 pipeline 级的。

## 3. 失败路径

**一、双写里一个后端挂了。** 用 `one-dead.yaml`（`otlp/dead` 指向 `127.0.0.1:9`）：

```text
$ docker logs otel509d | grep retry_sender
info  internal/retry_sender.go:126  Exporting failed. Will retry the request after interval.
  {"otelcol.component.id": "otlp/dead", "otelcol.signal": "traces",
   "error": "rpc error: code = Unavailable ... connection refused",
   "interval": "5.951724626s"}
$ wc -l .cache/data-dead/new.jsonl
1                       # 3 个 span 合成 1 次导出，健康后端一条没少
```

**二、配置字段拼错。** 用 `typo.yaml`（`endpoint` → `endpiont`）：

```text
$ ... validate --config=/etc/otelcol/config.yaml
Error: failed to get config: cannot unmarshal the configuration: ...
'protocols.http' has invalid keys: endpiont
$ echo $?
1
```

## 4. 回滚

```bash
docker run --rm -v "$PWD/configs/otel/rollback.yaml:/etc/otelcol/config.yaml:ro" \
  otel/opentelemetry-collector-contrib:0.121.0 validate --config=/etc/otelcol/config.yaml
echo $?
```

```text
0
```

回滚 = 把 `exporters` 从 `[file/legacy, file/new]` 改回 `[file/legacy]`，重启生效。

## 未验证 / 残留条件

- 单机、单 Collector 实例；多副本时属性映射与采样要在网关做，未实跑 `loadbalancing` exporter。
- `file` exporter 代替真实后端；换成 Tempo / Prometheus 的 `otlp` 出口只改配置，未在本机接真实存储。
- 尾采样与双写组合未实跑；回滚采样配置会放大后端写入，正文按 50.3 的结论引用。
- 概率采样的条数每次会漂；本包演示用 `TraceIDRatioBased(1.0)` 全采，避免条数浮动。
- `otelcol validate` 在本版本成功时无输出，只以退出码判断。

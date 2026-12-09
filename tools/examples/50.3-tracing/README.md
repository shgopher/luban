# 50.3-tracing：Trace / Span / 上下文传播 / 采样（实验包）

[50.3 链路（Trace / Span / 上下文传播 / 采样）](../../../v2/L4-组件与技术/50-可观测性/50.3-链路.md) 的配套代码与真实组件实验。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `propagation/main.go` | 原理层：不用 SDK，只用 W3C `traceparent` 手动 inject/extract，对比“三跳都注入”与“网关吞掉 header” | ✅ 实跑 |
| `chain/main.go` | 生产层：gateway → order → inventory，OTel SDK 1.48.0 + `otelhttp` 0.73.0 自动埋点，OTLP/HTTP 上报；`-break goroutine` 复现断链 | ✅ 实跑 |
| `sampling/main.go` | 1000 条 trace（10 错误 / 100 慢 / 890 正常），全量发给 Collector，由 Collector 决定采样 | ✅ 实跑 |
| `configs/otel/dev.yaml` | Collector 0.121.0：不采样，只落地文件，用来查链路完整性 | ✅ `validate` + 实跑 |
| `configs/otel/head.yaml` | 头采样 10%（`probabilistic_sampler`） | ✅ `validate` + 实跑 |
| `configs/otel/tail.yaml` | 尾采样：`status_code=ERROR` 全留 + `latency>500ms` 全留 + 其余 10% | ✅ `validate` + 实跑 |
| `scripts/collector.sh` | 按配置起/重启 Collector | ✅ |
| `scripts/fetch.sh` / `scripts/report.py` | 从容器取出 `spans.jsonl` 并统计 span / trace / 错误 / 完整树 | ✅ |

## 依赖与本地跑法

- Go 1.27（`go.mod` 已钉 `otel` 1.48.0、`otelhttp` 0.73.0）
- Docker 29.9 + `otel/opentelemetry-collector-contrib:0.121.0`

```bash
cd tools/examples/50.3-tracing
bash scripts/collector.sh dev          # 起 Collector（4318 OTLP/HTTP，8888 metrics）
go run ./chain -n 20 -err 20            # 20 个请求，其中 20% 库存失败
bash scripts/fetch.sh && python3 scripts/report.py .cache/spans.jsonl
```

### 1. 原理层：断链长什么样

```bash
go run ./propagation
```

真实输出（span id 由计数器生成，可复现）：

```text
A 三跳都注入 traceparent：
  span   gateway   trace=4bf92f35 id=00000001 parent=0ba902b7
  span   order     trace=4bf92f35 id=00000002 parent=00000001
  span   inventory trace=4bf92f35 id=00000003 parent=00000002
  => 3 条 span，1 棵 trace

B gateway 忘记注入（模拟网关剥离 header）：
  span   gateway   trace=4bf92f35 id=00000004 parent=0ba902b7
  [断链] order     没收到 traceparent，新起 trace deadbeef
  span   order     trace=deadbeef id=00000005 parent=-
  span   inventory trace=deadbeef id=00000006 parent=00000005
  => 4 条 span，2 棵 trace
```

A 里三个 span 的 `parent` 依次咬合，成一棵树；B 里 gateway 单独一棵（只有 1 个 span），order 和 inventory 落到新 trace `deadbeef` 上，父节点丢了。

### 2. 生产层：OTel SDK + otelhttp

```bash
bash scripts/collector.sh dev
go run ./chain -n 20 -err 20
bash scripts/fetch.sh && python3 scripts/report.py .cache/spans.jsonl
```

真实输出（`5xx` 数量随 `-err` 抽样浮动）：

```text
发送 20 个请求，其中 5xx 3 个；SDK 采样比例 1.00
取回 spans.jsonl 行数: 1
文件           .cache/spans.jsonl
span 数        120
trace 数       20
错误 trace     3
慢 trace(>=500ms) 0
完整 trace 树  20
按服务         {'gateway': 40, 'order': 60, 'inventory': 20}
```

每个请求 6 个 span（gateway 的 client/server、order 的 client/server 与 `SELECT orders`、inventory 的 server），20 个请求 120 个 span、20 棵完整树。注意 `SELECT orders` 是进程内 span：边车方案看不到它。

一条 trace 展开后的形状（从文件里按 `traceId` 取）：

```text
gateway    POST /checkout  kind=2 (server)  parent=-
gateway    POST /checkout  kind=3 (client)  parent=<server span>
order      POST /order     kind=2 (server)  parent=<gateway client span>
order      POST /order     kind=3 (client)  parent=<order server span>
order      SELECT orders   kind=1 (internal) parent=<order server span>
inventory  GET /stock      kind=2 (server)  parent=<order client span>
```

### 3. 失败路径：异步段丢 context

```bash
bash scripts/collector.sh dev
go run ./chain -n 20 -break goroutine
bash scripts/fetch.sh && python3 scripts/report.py .cache/spans.jsonl
```

```text
发送 20 个请求，其中 5xx 0 个；SDK 采样比例 1.00
span 数        140
trace 数       40
错误 trace     0
慢 trace(>=500ms) 0
完整 trace 树  20
按服务         {'gateway': 40, 'order': 80, 'inventory': 20}
```

40 棵 trace、只有 20 棵完整：20 条 `async.notify` 全部没有 `parentSpanId`（`go func(){ ... context.Background() ... }()`），每条都成了独立 trace。

### 3.5 SDK 头采样：`ParentBased(TraceIDRatioBased(0.1))`

```bash
bash scripts/collector.sh dev
go run ./chain -n 200 -ratio 0.1 -err 10
bash scripts/fetch.sh && python3 scripts/report.py .cache/spans.jsonl
```

```text
发送 200 个请求，其中 5xx 18 个；SDK 采样比例 0.10
span 数        108
trace 数       18
错误 trace     1
慢 trace(>=500ms) 0
完整 trace 树  18
```

200 个请求留下 18 棵完整树（10% 上下浮动），18 条错误只留下 1 条。关键在 `ParentBased`：下游看到上游 `traceparent` 的 `sampled=00` 就不再采，整棵树要么全在、要么全不在。

### 4. 采样：同一批 1000 条 trace，只换 Collector 配置

```bash
# 头采样
bash scripts/collector.sh head
go run ./sampling -n 1000
sleep 3 && docker cp otel503:/data/spans.jsonl .cache/spans-head.jsonl
python3 scripts/report.py .cache/spans-head.jsonl

# 尾采样
bash scripts/collector.sh tail
go run ./sampling -n 1000
sleep 8 && docker cp otel503:/data/spans.jsonl .cache/spans-tail.jsonl
python3 scripts/report.py .cache/spans-tail.jsonl
curl -s localhost:8888/metrics | grep tail_sampling
```

头采样 10%（真实输出，概率型，每次会漂）：

```text
span 数        288
trace 数       96
错误 trace     0
慢 trace(>=500ms) 12
完整 trace 树  96
```

尾采样（`decision_wait: 5s`，等 8 秒再取）：

```text
span 数        531
trace 数       177
错误 trace     10
慢 trace(>=500ms) 100
完整 trace 树  177
```

Collector 自身的计数（同一次尾采样实验）：

```text
otelcol_processor_tail_sampling_count_traces_sampled_total{policy="errors",sampled="true"} 10
otelcol_processor_tail_sampling_count_traces_sampled_total{policy="slow",sampled="true"} 100
otelcol_processor_tail_sampling_count_traces_sampled_total{policy="baseline",sampled="true"} 73
```

10 条错误一条不少、100 条慢请求一条不少；头采样那次 10 条错误留下 0 条。三条策略是“或”，同一个 trace 可能同时命中两条，所以三个数与文件里的 177 不完全相加。

### 5. 配置校验

```bash
for c in dev head tail; do
  docker run --rm -v "$PWD/configs/otel/$c.yaml:/etc/otelcol/config.yaml:ro" \
    otel/opentelemetry-collector-contrib:0.121.0 validate --config=/etc/otelcol/config.yaml
  echo "$c exit=$?"
done
```

```text
dev exit=0
head exit=0
tail exit=0
```

`validate` 通过不等于采样生效：`validate` 只查字段合法性，链路是否真通、策略是否真保留错误，要看第 4 节的 span 数与 `otelcol_processor_tail_sampling_*` 指标。

## 未验证 / 残留条件

- 单机、单 Collector 实例，未压测；尾采样“同一 trace 到同一实例”的要求只在单实例下天然成立，多实例需加 `loadbalancing` exporter（本节未实跑）。
- `latency` 策略的 500 ms 门槛按本实验的合成时间戳设定，生产要按自己的 P99 设。
- 尾采样文件条数与指标数存在偏差（决策窗口、batch flush 与策略重叠共同导致），正文按“文件为落地证据、指标为决策证据”分别引用。
- 概率型采样的具体条数每次会漂（头采样 10% 落在 7%–12% 都正常）。

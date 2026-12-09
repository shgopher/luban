# 50.2-logging：结构化日志、trace_id、分级与采样（实验包）

[50.2 日志：结构化、trace_id、分级、采样](../../../v2/L4-组件与技术/50-可观测性/50.2-日志.md) 的配套代码与真实组件实验。

| 目录 / 文件 | 是什么 |
|---|---|
| `before/main.go` | 三个服务用 `fmt.Printf` 打自由文本，四个请求混在一屏，没有 `trace_id` |
| `after/main.go` | 同一组请求改成 `slog` JSON + `traceHandler` 自动注入 `trace_id`/`span_id`；`-n` 生成任意条数 |
| `sampling/main.go` | 10000 个请求，对比四种采样策略留下的错误证据（确定性哈希，结果可复现） |
| `configs/vector/vector.yaml` | Vector 0.49.0：file → JSON 解析 → 丢 DEBUG → INFO 按 trace 1% → Loki |
| `configs/otel/otel-collector.yaml` | OTel Collector contrib 0.121.0：filelog → transform → batch → file/debug |
| `configs/filebeat/filebeat.yml` | Filebeat 8.15.3：filestream + ndjson + ES 模板（**未实跑**，见下） |
| `configs/loki/loki-config.yaml` | 单节点 Loki 3.4.2（filesystem + tsdb schema v13，开 structured metadata） |

## 本地跑 Go 部分

```bash
cd tools/examples/50.2-logging
go run ./before
go run ./after -n 4
mkdir -p .cache && go run ./after -n 1000 > .cache/order.jsonl   # 给 Vector / OTel 用
go run ./sampling
```

`before` 的真实输出（时间戳会变）：

```text
2026-12-09 06:39:25.525 request /api/orders/o_8812 start
2026-12-09 06:39:25.525 create order o_8812 failed: context deadline exceeded
2026-12-09 06:39:25.525 stock check timeout for sku 6601
2026-12-09 06:39:25.525 request /api/orders/o_8813 start
2026-12-09 06:39:25.525 create order o_8813 ok
2026-12-09 06:39:25.525 stock check ok for sku 6601
```

`after -n 4` 的第一条（`trace_id`/`span_id` 每跳不同，时间戳与 `duration_ms` 会漂）：

```json
{"time":"2026-12-09T06:51:45.833491+08:00","level":"INFO","msg":"request started","service.name":"order","deployment.environment.name":"prod","http.request.method":"POST","route":"/orders/{id}","trace_id":"4bf92f3577b34da6a3ce929d000000001","span_id":"00f067aa00000001"}
```

`sampling` 的真实输出：

```text
请求总数 10000：系统错误 10（0.1%），业务拒绝 3000（30%），成功 6990

策略                                           保留条数       其中系统错误     日志算出的错误率
A1 级别（业务拒绝误打 ERROR）                          3079           10        0.32%
A2 级别（业务拒绝 INFO + reason）                     106           10        9.43%
B  均匀 1%（不看级别）                                 96            0        0.00%
C  按 key（t_42 全留，其余 1%）                       196            1        0.51%
```

## 组件实验（Docker，macOS aarch64 / Docker 29.9.2）

### 1. Loki

```bash
docker run -d --name loki502 -p 3100:3100 \
  -v "$PWD/configs/loki/loki-config.yaml:/etc/loki/local-config.yaml:ro" \
  grafana/loki:3.4.2 -config.file=/etc/loki/local-config.yaml
curl -s localhost:3100/ready
```

### 2. Vector 0.49.0

先 `go run ./after -n 1000 > .cache/order.jsonl`（3000 行），再：

```bash
docker run --rm -v "$PWD/configs/vector/vector.yaml:/etc/vector/vector.yaml:ro" \
  timberio/vector:0.49.0-debian validate --no-environment /etc/vector/vector.yaml

docker run -d --name vector502 --add-host=host.docker.internal:host-gateway \
  -v "$PWD/configs/vector/vector.yaml:/etc/vector/vector.yaml:ro" \
  -v "$PWD/.cache:/logs:ro" \
  timberio/vector:0.49.0-debian --config /etc/vector/vector.yaml
```

查 Loki 的实际计数：

```bash
curl -sG localhost:3100/loki/api/v1/query \
  --data-urlencode 'query=sum by (level) (count_over_time({service="order"}[1h]))'
```

真实结果（输入 3000 行 = INFO 2800 / ERROR 100 / WARN 100）：

```text
ERROR 100   WARN 100   INFO 43（15 个 trace）
```

按 trace 查完整链路：

```bash
curl -sG localhost:3100/loki/api/v1/query_range \
  --data-urlencode 'query={service="order"} | trace_id="4bf92f3577b34da6a3ce929d000000001"'
```

只返回 `WARN` + `ERROR` 两条——入口的 `INFO` 被 1% 采样丢掉，正文用它说明「按级别采样会切碎 trace」。

### 3. OTel Collector 0.121.0

```bash
docker run --rm -v "$PWD/configs/otel/otel-collector.yaml:/etc/otelcol/config.yaml:ro" \
  otel/opentelemetry-collector-contrib:0.121.0 validate --config=/etc/otelcol/config.yaml
# 成功时无输出、退出码 0
docker run -d --name otel502 \
  -v "$PWD/configs/otel/otel-collector.yaml:/etc/otelcol/config.yaml:ro" \
  -v "$PWD/.cache:/logs:ro" -v "$PWD/.cache/out:/out" \
  otel/opentelemetry-collector-contrib:0.121.0 --config=/etc/otelcol/config.yaml
```

导出文件 `.cache/out/otel-logs.json` 是 JSONL，每行一个 batch。实测 3000 条记录，首条：

```text
timeUnixNano 1796773253932768000
resource: service.name=order, deployment.environment.name=prod, telemetry.sdk.name=otel-collector
attrs:    log.file.name, time, trace_id, level, msg, http.request.method, route, span_id
```

### 4. Elasticsearch 8.15.3：mapping 对比

动态 mapping（不写 mapping 直接写文档）会把 `trace_id` 推断成 `text`，按它聚合报 `fielddata` 错：

```bash
curl -s -XPOST 'localhost:9200/logs-dynamic/_search' -H 'Content-Type: application/json' \
  -d '{"size":0,"aggs":{"by_trace":{"terms":{"field":"trace_id"}}}}'
```

```text
Fielddata is disabled on [trace_id] in [logs-dynamic]. Text fields are not optimised ...
Please use a keyword field instead.
```

显式 mapping 把 `trace_id` 建成 `keyword` 后，同一聚合返回：

```json
{"buckets":[
  {"key":"4bf92f3577b34da6a3ce929d000000001","doc_count":2},
  {"key":"4bf92f3577b34da6a3ce929d000000002","doc_count":1}
]}
```

### 5. Filebeat 8.15.3：未验证

本机两次 `docker pull docker.elastic.co/beats/filebeat:8.15.3` 都在拉 blob 时超时，配置**没有实跑**。缺的条件只有镜像；有镜像后执行：

```bash
docker run --rm -v "$PWD/configs/filebeat/filebeat.yml:/usr/share/filebeat/filebeat.yml:ro" \
  docker.elastic.co/beats/filebeat:8.15.3 test config -c /usr/share/filebeat/filebeat.yml
```

看到 `Config OK`、并且真往 ES 写一批日志后，才能把 `configs/filebeat/filebeat.yml` 算作已验证。

## 哪些数字会漂

- 所有时间戳、`duration_ms`（本机为空闲状态，几乎都是 0–1 ms）。
- `sampling` 的保留条数：确定性哈希对固定 10000 条输入是稳定的，换输入规模会变。
- Loki 的 INFO 条数：1% 是按 trace 哈希，实际留下的 trace 数服从二项分布（本机 1000 个请求留下 15 个，即 43 条 INFO）。
- ES 的 `took`：本机受 GC 影响是秒级（21 s），不代表生产性能。

## 清理

```bash
docker rm -f loki502 vector502 otel502 es502
rm -rf .cache
```

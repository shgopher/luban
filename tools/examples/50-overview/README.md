# 50-overview：一条收窄路径（指标 → 链路 → 日志）

[50 章概论](../../../v2/L4-组件与技术/50-可观测性/0-概论.md) 的配套实验包。目标是回答概论里的三个问题，而不是再讲一遍三件套：

1. 同一个慢请求，指标、链路、日志各留下什么、各答不了什么；
2. 为什么顺序只能是「指标 → 链路 → 日志」，反过来先把日志翻一遍差在哪；
3. 三种信号靠什么缝在一起（`trace_id`），缝不上时会长什么样。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `principle/main.go` | 原理层：纯内存，1000 个请求、3% 慢路径，比较「指标聚合 / 链路树 / 日志行」各自能回答什么 | ✅ `go run` 实跑 |
| `service/main.go` | 生产层：真实 `client_golang` 1.25.0 埋点 + OTel SDK 1.48.0 链路 + slog JSON 日志；两个端口模拟两个服务，`traceparent` 真的走网络 | ✅ 本机实跑 |
| `configs/prometheus.yml` | Prometheus 3.5.0 抓 `:9110`，2s 间隔 | ✅ 实跑 |
| `scripts/prom.sh` | 起一个干净的 Prometheus 容器（端口 9091） | ✅ |
| `scripts/load.sh` | 持续打下单流量（8 并发，默认 30 秒） | ✅ |
| `scripts/query.py` | 调 Prometheus `/api/v1/query`，一行一个结果 | ✅ |

## 依赖与本机跑法

- Go 1.27
- Docker 29.9 + `prom/prometheus:v3.5.0`
- 端口：9110 / 9111（服务）、9091（Prometheus）

```bash
cd tools/examples/50-overview

# 原理层：不需要任何后端
go run ./principle

# 生产层
go build -o .cache/svc ./service
./.cache/svc -addr :9110 -pay-addr :9111 &
bash scripts/prom.sh
bash scripts/load.sh 30
python3 scripts/query.py 'histogram_quantile(0.99, sum by (le) (rate(checkout_duration_seconds_bucket[1m])))'
curl -s localhost:9110/debug/tree
```

> 沙箱里 `GOCACHE` / `GOMODCACHE` 指向用户目录会被拒绝时，改成包内目录：
> `GOCACHE=$PWD/.cache/gobuild GOMODCACHE=$PWD/.cache/gomodcache go build -o .cache/svc ./service`。

## 1. 原理层：三个信号各答什么

`go run ./principle` 真实输出：

```text
模拟 1000 个请求：970 个 40ms，30 个 2400ms

① 指标（写入前聚合，样本已不可找回）
   平均耗时   = 110800 ÷ 1000 = 110.8ms
   P99        ≈ 2333ms（落在 (2000ms, 2500ms] 桶，真实值 2400ms，误差 -2.8%）
   慢请求占比 = 3%
   能回答：有没有事、多严重、从几点起
   答不了：是哪一笔请求、慢在哪一跳

② 链路（采样 5%，50 棵 trace，其中 2 棵是慢请求）
   POST /checkout                2400ms
     order.create                2390ms
       db.insert orders             8ms
       db.update order_audit     2280ms
       payment.charge              60ms
   trace_id = 4bf92f3577b34da6a3ce929d0e0e4736
   能回答：哪一笔、慢在哪一跳
   答不了：这一跳为什么慢（span 只有名字和耗时）

③ 日志（按 trace_id 过滤）
   {"msg":"checkout start","trace_id":"4bf9...4736","user":"u-1042"}
   {"msg":"order created","trace_id":"4bf9...4736","order_id":"o-88213"}
   {"msg":"db update slow","trace_id":"4bf9...4736","table":"order_audit","wait_ms":2280}
   {"msg":"checkout done","trace_id":"4bf9...4736","ms":2400,"code":200}
   能回答：为什么慢（在等 order_audit 的行锁）

   拼不上的一行（没有 trace_id）：
   {"msg":"slow query","sql":"UPDATE order_audit ...","ms":2280}
   → 只能靠「同一秒」去猜它属于哪一笔，请求一多就猜不准
```

读法：

- 平均值 110.8ms 和 P99 2.3s 是同一份数据；只报平均值，这次事故在报表上不存在。
- 指标只知道「3% 的请求慢、P99 落在 (2s, 2.5s] 桶」，不知道是哪一笔——直方图在写入前就把样本聚合掉了。
- 链路知道是哪一笔、慢在 `db.update` 这一跳，但 span 里只有名字和耗时，没有「为什么」。
- 日志有原因（等 `order_audit` 行锁 2280ms），但必须靠 `trace_id` 才能只捞出这四行；少一行 `trace_id` 就拼不上。

## 2. 生产层：真实 Prometheus + 真实查询

### 2.1 指标：先确认「有没有事、多严重」

```bash
python3 scripts/query.py 'histogram_quantile(0.99, sum by (le) (rate(checkout_duration_seconds_bucket[1m])))'
python3 scripts/query.py 'sum(rate(checkout_duration_seconds_sum[1m])) / sum(rate(checkout_duration_seconds_count[1m]))'
python3 scripts/query.py 'sum(rate(checkout_duration_seconds_count[1m]))'
python3 scripts/query.py '1 - (sum(rate(checkout_duration_seconds_bucket{le="2.0"}[1m])) / sum(rate(checkout_duration_seconds_count[1m])))'
```

2026-12-09 本机真实输出：

```text
- => 2.348170731707317
- => 0.14835222369879514
- => 21.521023915181264
- => 0.032931726907630576
```

也就是：P99 2.35s、平均 148ms、21.5 请求/秒、慢请求占 3.3%。**平均 148ms 看起来完全正常**，这正是先看分位数的理由。

### 2.2 链路：再确认「哪一笔、哪一跳」

```bash
curl -s localhost:9110/debug/tree
```

真实输出（trace_id 每次不同）：

```text
trace 31b6eb407f8c11024442bdfa0dddd57c（6 个 span）
POST /checkout                     2354ms
└─ order.create                     2354ms  ← 慢
   ├─ db.insert orders                    8ms
   ├─ db.update order_audit            2284ms  ← 慢
   └─ payment.charge                     61ms
      └─ POST /pay                          60ms
```

`db.update order_audit` 占 2284 / 2354 ≈ 97%，到此范围已经从「整个下单接口」收窄到「一条 UPDATE」。

### 2.3 日志：最后确认「为什么」

```bash
ID=$(curl -s localhost:9110/debug/tree | sed -n '1s/^trace \([0-9a-f]*\).*/\1/p')
grep "$ID" .cache/logs.jsonl
```

真实输出：

```text
{"time":"2026-12-09T23:30:34.443168+08:00","level":"INFO","msg":"checkout start","user":"u-2","slow":true,"trace_id":"31b6eb407f8c11024442bdfa0dddd57c","span_id":"3482b41a3144574b"}
{"time":"2026-12-09T23:30:34.451991+08:00","level":"WARN","msg":"db update slow","table":"order_audit","wait_ms":2280,"trace_id":"31b6eb407f8c11024442bdfa0dddd57c","span_id":"d4571f5580722715"}
{"time":"2026-12-09T23:30:36.797575+08:00","level":"INFO","msg":"payment charged","order":"o-88213","trace_id":"31b6eb407f8c11024442bdfa0dddd57c","span_id":"0e9e8b24a02abf8f"}
{"time":"2026-12-09T23:30:36.798062+08:00","level":"INFO","msg":"checkout done","ms":2354,"code":200,"trace_id":"31b6eb407f8c11024442bdfa0dddd57c","span_id":"5d04af338bec54ba"}
```

`wait_ms=2280` 与链路的 2284ms 对得上：不是代码算得慢，是在等行锁。

## 3. 两条失败路径、一条回退

### 3.1 日志少写 `trace_id`：链路还在，日志拼不上

```bash
./.cache/svc -addr :9120 -pay-addr :9121 -log .cache/logs-breakjoin.jsonl -break-join &
# 打流量后取慢 trace 的 id
grep -c "$ID" .cache/logs-breakjoin.jsonl
```

真实输出：`3`（完整时是 `4`）。少的那一行正是 `db update slow`：

```text
{"time":"...","level":"WARN","msg":"db update slow","table":"order_audit","wait_ms":2280}
```

结论：日志的 `trace_id` 必须由框架从 context 自动注入，手写一定会漏。

### 3.2 不传 `traceparent`：链路断了，变成两棵树

```bash
./.cache/svc -addr :9130 -pay-addr :9131 -log .cache/logs-breakprop.jsonl -break-propagation &
```

真实输出：

```text
trace e5ec0990b99955f0f76adadeed8fb908（5 个 span）
POST /checkout                     2361ms
└─ order.create                     2361ms  ← 慢
   ├─ db.insert orders                    9ms
   ├─ db.update order_audit            2288ms  ← 慢
   └─ payment.charge                     63ms
```

支付服务那棵树另起了一个 trace（`7548bfcca91cc9326cfa1416ba74032c`，只有 1 个 `POST /pay` span）。链路断在哪一跳，从树上看不出来——因为断点本身不在树里。

### 3.3 回退：关链路，指标和日志照常

```bash
./.cache/svc -addr :9140 -pay-addr :9141 -otel=false &
curl -s -o /dev/null -w '%{http_code}\n' localhost:9140/debug/tree   # 404
curl -s localhost:9140/metrics | grep -c checkout_duration_seconds_bucket  # 9
```

链路是增强项，不是单点：关掉之后下单、指标、日志都不受影响。

## 4. 会漂的数

- `trace_id` / `span_id` / 日志时间戳每次不同；
- 慢请求计数取决于注入计数器与并发交错，`3.3%` 会在 3% 上下浮动；
- P99 由直方图桶插值算出，会在 2.3–2.5s 之间漂；桶边界是 `2s / 2.5s`，别拿它当毫秒级真值；
- 本机是单实例、单机 Prometheus，没有多副本、没有远程存储，不代表生产容量。

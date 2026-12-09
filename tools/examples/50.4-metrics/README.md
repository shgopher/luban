# 50.4-metrics：度量（四黄金指标 / 直方图 / 基数爆炸）实验包

[50.4 度量：四黄金指标、直方图、基数爆炸](../../../v2/L4-组件与技术/50-可观测性/50.4-度量.md) 的配套代码与真实组件实验。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `histogram/main.go` | 原理层：手写累积桶 + 桶内插值，对比「两个 P99 取平均」与「先合并桶再算」 | ✅ `go run` 实跑 |
| `service/main.go` | 生产层：`client_golang` 1.25.0 埋点（Counter / Histogram / Summary / Gauge），可扮演正常、粗桶、标签爆炸、抓取超时四种实例 | ✅ `go run` + Prometheus 抓取 |
| `configs/prometheus/prometheus.yml` | Prometheus 3.5.0：抓 A/B/C + 自己，5s 间隔 | ✅ `promtool check config` + 实跑 |
| `configs/prometheus/rules.yml` | recording rule：`route:http_request_duration_seconds:p99` | ✅ `promtool check rules` + 实跑 |
| `configs/prometheus/prometheus-leak.yml` | 只抓标签爆炸的 D，不做治理 | ✅ 实跑 |
| `configs/prometheus/prometheus-relabel.yml` | 用 `metric_relabel_configs` 把高基数指标整条丢掉 | ✅ 实跑 |
| `configs/prometheus/prometheus-timeout.yml` | 失败路径：`scrape_timeout: 1s` 对上一个 2s 才返回的 `/metrics` | ✅ 实跑 |
| `scripts/prom.sh` | 起一个干净的 Prometheus 容器（每次全新 TSDB） | ✅ |
| `scripts/query.py` | 调 `/api/v1/query`，一行一个结果 | ✅ |
| `scripts/run-baseline.sh` / `run-cardinality.sh` | 两组实验的查询清单 | ✅ |

## 依赖与本机跑法

- Go 1.27（`go.mod` 已钉 `client_golang` 1.25.0）
- Docker 29.9 + `prom/prometheus:v3.5.0`
- 端口占用：9101–9105（服务）、9090（Prometheus）

```bash
cd tools/examples/50.4-metrics
# 原理层
go run ./histogram

# 生产层：三台实例（A 细桶 2% 慢、B 细桶 3% 慢、C 粗桶 2% 慢）
go build -o .cache/svc ./service
.cache/svc -addr :9101 -slow-every 50 -slow-ms 115 &
.cache/svc -addr :9102 -slow-every 33 -slow-ms 290 &
.cache/svc -addr :9103 -slow-every 50 -slow-ms 115 -coarse &
bash scripts/prom.sh prometheus.yml
sleep 80   # 等 rate[1m] 与 recording rule 出数
bash scripts/run-baseline.sh
```

## 1. 原理层：分位数不可加

`go run ./histogram` 真实输出：

```text
两个实例各 10 万请求；合并后真实 P99 = 120ms

| 桶粒度 | A 的 P99 | B 的 P99 | 两个 P99 取平均 | 桶合并后 P99 | 误差 |
|---|---|---|---|---|---|
| ×1.2（42 桶） | 111ms | 303ms | 207ms | 132ms | +10% |
| ×2.5（9 桶） | 78ms | 338ms | 208ms | 189ms | +58% |

99.9% 请求 5ms、0.1% 请求 2000ms：平均值 7.0ms（看起来健康），P99.9 = 2000ms
```

读法：

- 平均法在两档桶宽下都算出约 207ms，真实 120ms——**错误与桶宽无关**，它是分位数不可加导致的。
- 桶合并后 132ms（×1.2）、189ms（×2.5）：**桶越粗，插值误差越大**。桶宽比 `r` 的相对误差约 `(r−1)/2`。

## 2. 生产层：Prometheus 3.5.0 真实查询

### 2.1 每台实例各算各的 P99

```bash
python3 scripts/query.py 'histogram_quantile(0.99, sum by (le,instance) (rate(http_request_duration_seconds_bucket{route="/checkout"}[1m])))'
```

真实输出（2026-12-09 本机）：

```text
instance=a => 0.11002393822393822
instance=b => 0.28365816326530613
instance=c => 0.17494807692307698
```

A 的慢请求是 115ms，算出 110ms；B 的慢请求是 290ms，算出 284ms；C 与 A 同分布但桶粗，算出 175ms——**同一份数据，只换桶边界就差了 52%**。

### 2.2 错误做法：两个 P99 取平均

```text
avg(histogram_quantile(0.99, sum by (le,instance) (...))) => 0.18954339280410712
```

### 2.3 正确做法：先逐桶相加，再算分位

```text
histogram_quantile(0.99, sum by (le) (rate(..._bucket{route="/checkout",instance=~"a|b"}[1m]))) => 0.2670522959183675
```

A+B 合并后的真实 P99 是 290ms（2.5% 慢请求，99% 落进 B 的慢桶）：

- 平均法 190ms，低估 34%；
- 桶合并 267ms，误差 −8%，来自桶内插值的均匀分布假设。

### 2.4 Summary 在服务端根本没法合并

```text
http_request_duration_seconds_summary{quantile="0.99",route="/checkout"}
instance=a => 0.122254708
instance=b => 0.339993041
instance=c => 0.135411958

avg(...) => 0.1992199023333333
histogram_quantile(0.99, sum by (le) (..._summary_bucket)) => (empty)
```

Summary 只有 `quantile` 标签，没有 `le`，服务端拿不到桶，`histogram_quantile` 直接查空。取平均 199ms，真实 290ms，错 31%。

### 2.5 recording rule：桶布局不一致时静默算错

`prometheus.yml` 同时抓 A/B/C，C 是粗桶。规则 `route:http_request_duration_seconds:p99` 把三者一起 `sum by (le)`：

```text
route:http_request_duration_seconds:p99{route="/checkout"} => 0.40094416308897873
```

同一时刻手动查：把三台一起合并是 400ms，只合并 A+B 是 267ms。

```text
histogram_quantile(0.99, sum by (le) (rate(..._bucket{route="/checkout"}[1m]))) => 0.40071319816299283
histogram_quantile(0.99, sum by (le) (rate(..._bucket{route="/checkout",instance=~"a|b"}[1m]))) => 0.2669875800645302
```

**400ms 是错的。** 两套 `le` 取并集后，累积计数不再成立。这是本节最值得记住的失败路径：不报错、不告警，只是数字悄悄错了 50%。

## 3. 基数爆炸：5 万个 user_id

```bash
.cache/svc -addr :9104 -leak -users 50000 -qps 0 &
bash scripts/prom.sh prometheus-leak.yml
sleep 30
bash scripts/run-cardinality.sh
```

真实输出：

```text
up{job="leak"} => 1
prometheus_tsdb_head_series => 50648
count(http_requests_by_user_total) => 50000
scrape_duration_seconds{job="leak"} => 0.146016542
/metrics 体积：3,297,650 B
```

治理后（`prometheus-relabel.yml`，整条 drop）：

```text
prometheus_tsdb_head_series => 648
count(http_requests_by_user_total) => (empty)
scrape_duration_seconds{job="leak"} => 0.120520126
```

注意最后一行：**relabel 把序列从 5 万降到 0，抓取仍然要 120ms**——`/metrics` 的渲染发生在 relabel 之前。relabel 省的是存储和索引，不是客户端 CPU。所以第一优先级是「埋点处不放」。

## 4. 失败路径：抓取超时

```bash
.cache/svc -addr :9105 -metrics-delay 2s -qps 0 &
bash scripts/prom.sh prometheus-timeout.yml
sleep 20
```

真实输出：

```text
http://host.docker.internal:9105/metrics  down
lastError: Get "http://host.docker.internal:9105/metrics": context deadline exceeded

up{job="slow-metrics"} => 0
scrape_duration_seconds{job="slow-metrics"} => 1.001629459
```

`up=0` 是最诚实的信号：抓不到就是抓不到，不会因为上次的值还在就假装健康。但它同时也说明**看板上的曲线会停在旧值**，告警要同时盯 `up` 和 `scrape_duration_seconds`。

## 5. 可退

- 配置级回滚：恢复上一份 `prometheus.yml`，`curl -X POST localhost:9090/-/reload`（容器需 `--web.enable-lifecycle`，`scripts/prom.sh` 已带）。
- 治理级降级：先用 `metric_relabel_configs` 把整条指标 drop 掉止血（第 3 节已验证），再改埋点；不要用 `labeldrop` 删 `user_id`——N 条序列会塌成同一组标签，同一时间戳出现多个值，抓取报 duplicate sample。
- 精度与基数的取舍：桶的数量直接等于序列数，加桶前先算「桶数 × 路由数」：每个桶都是一条 `_bucket` 序列，桶翻倍，序列数与存储一起翻倍。

## 6. 哪些数字会漂

- P99 查询结果每次运行会在 ±5% 内漂移（rate 窗口、抓取对齐、sleep 精度）；
- Summary 的分位数由客户端 CKMS 算法估算，自身就有 ±1% 相对误差；
- `head_series` 包含 Prometheus 自监控的约 600 条序列，所以治理后是 648 而不是 0；
- 50,000 序列的抓取耗时随机器不同在 100–200ms 之间。

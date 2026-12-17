# 50.1-cost-model：三支柱成本模型（基数爆炸 / 后端压缩成本 / 抓取超时）实验包

[50.1 三支柱与成本模型](../../../v2/L4-组件与技术/50-可观测性/50.1-三支柱与成本模型.md) 的配套代码与真实组件实验。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `principle/main.go` | 原理层：三条成本公式跑成表格（1000 QPS、2 万序列、日志/链路量级假设） | ✅ `go run ./principle` 实跑 |
| `service/main.go` | 生产层：`client_golang` 1.25.0 埋点的 Go 服务，`-tenant-count` 控制序列数是 200 / 20 000 / 200 000 | ✅ 实跑 + Prometheus 抓取 |
| `configs/prometheus.yml` | Prometheus 3.5.0 抓低基数（:9101）、高基数（:9102）和自身 | ✅ 实跑 |
| `configs/victoriametrics-scrape.yml` | VictoriaMetrics 用同一份抓取配置抓同两个目标 | ✅ 实跑 |
| `configs/prometheus-timeout.yml` | 失败路径：20 万序列目标 + 100ms 抓取超时 | ✅ 实跑，`up=0` |
| `scripts/run.sh` | 一键起：两个 Go 实例 + Prometheus（15d / 200GB）+ VM | ✅ |
| `scripts/gen_dataset.py` | 生成同一批样本（OpenMetrics / VM 文本两种格式）用于后端对比 | ✅ 实跑 |
| `scripts/timeout-demo.sh` | 一键复现「基数把抓取撑超时」 | ✅ |
| `scripts/down.sh` | 收回：停服务、删容器和数据卷 | ✅ |
| `raw.txt` | 全部原始输出 | — |

## 依赖与本机跑法

- Go 1.27（`go.mod` 已钉 `client_golang` 1.25.0）
- Docker 29.x + `prom/prometheus:v3.5.0` + `victoriametrics/victoria-metrics:v1.127.0`
- 端口：9101 / 9102 / 9103（Go 服务）、9090（Prometheus）、8428（VM）、9091（失败路径 Prometheus）

```bash
cd tools/examples/50.1-cost-model
bash scripts/run.sh          # 起两个 Go 实例 + Prometheus + VM
sleep 120                    # 等几次 15s 抓取，再查下面的命令

curl -s localhost:9090/api/v1/status/flags | tr ',' '\n' | grep retention
curl -s localhost:9090/api/v1/status/tsdb | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; print(*d["seriesCountByMetricName"][:10], sep="\n")'
docker exec prom501 du -sh /prometheus

bash scripts/timeout-demo.sh # 失败路径
bash scripts/down.sh         # 收回
```

## 1. 原理层：三条成本公式

`go run ./principle` 真实输出见 `raw.txt` 第一节：指标 3 B/请求、日志 1000 B/请求（341×）、全采样链路 5000 B/请求（1705×）；30 天存储：指标 2 万序列 7.6 GB，指标 200 万序列 760.3 GB。指标按实测 2.2 B/样本，日志/链路常数为量级假设。

## 2. 生产层：把「每样本字节」测出来

### 2.1 基数：200 → 20 000 → 200 000 条序列

- `-tenant-count 0`：5 route × 4 code × 10 region = **200** 条；
- `-tenant-count 100`：加一个 100 取值的 `tenant` 标签 = **20 000** 条；
- `-tenant-count 1000`：**200 000** 条，`/metrics` 文本 15,676,170 字节。

Prometheus 抓取约 13 分钟后：`prometheus_tsdb_head_series` = **20 873**（20 200 条业务序列 + 约 670 条自身/抓取元数据）；`/api/v1/status/tsdb` 的 `seriesCountByMetricName` 第一行是 `{'name': 'order_requests_total', 'value': 20200}`；`du -sh /prometheus` = 6.6 MB（含未压缩 WAL）。

### 2.2 后端成本对比：同一批样本，两个后端

用 `scripts/gen_dataset.py` 生成同一批整数计数器样本：Prometheus 用 `promtool tsdb create-blocks-from openmetrics` 建真实块后量占用；VictoriaMetrics 用 `/api/v1/import/prometheus` 导入、`/internal/force_flush` 刷盘后量占用。

| 数据集 | 样本数 | Prometheus 块 | 每样本 | VictoriaMetrics | 每样本 |
|---|---:|---:|---:|---:|---:|
| A：200 序列 × 5760 点（15s×1 天） | 1,152,000 | 2436 KB | **2.17 B** | 664 KB | **0.59 B** |
| B：20 000 序列 × 96 点（900s×1 天） | 1,920,000 | 23732 KB | **12.66 B** | 4456 KB | **2.38 B** |

- A 每条序列样本多，索引可忽略，2.17 B/样本就是正文算例用的 2.2 B/样本；
- B 每条序列只有 96 个点，Prometheus 的索引 14.6 MB 占块大小 60%——高基数先贵在索引；同一份 B 在 VM 上是 2.38 B/样本。

### 2.3 失败路径：20 万序列把抓取撑超时

`scripts/timeout-demo.sh`：20 万序列目标 + `scrape_timeout: 100ms`，真实输出：

```text
/healthz 正常，/metrics 15,676,170 字节；
health: down
lastError: Get "http://host.docker.internal:9103/metrics": context deadline exceeded
lastScrapeDuration: 0.117732625
up= 0
```

### 2.4 可退

- 降基数：删掉 `tenant` 标签重新发布；或加 `metric_relabel_configs` 把该指标整条丢掉（见 [50.4 度量](../50.4-metrics/README.md) 的 relabel 实验）；
- 改保留期：改 `--storage.tsdb.retention.time` / `--storage.tsdb.retention.size` 后重启；
- 收回全部实验：`bash scripts/down.sh`（停 Go 进程、删三个容器和两个数据卷）。

## 数字边界

- `raw.txt` 的实测在 macOS 15.6 arm64 + Docker Desktop 上完成；Linux 上绝对值会略有差异，量级一致；
- 2.2 B/样本是「整数计数器、每条序列 5760 点、Prometheus 3.5.0 块压缩」下的数；值为浮点小数、序列样本很少或换后端都会变（本包实测 VM 0.59 B/样本）；
- 日志 500 B/条、压缩 5×、链路 span 500 B、压缩 3× 仍是量级假设；正文「算一笔账」里只有指标每样本字节来自实测。

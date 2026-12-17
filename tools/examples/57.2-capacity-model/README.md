# 57.2 容量模型：示例区

对应节：[57.2 容量模型](../../../v2/L5-工程效能/57-容量与成本治理/57.2-容量模型.md)

## 目录

```
principle/main.go            原理版：40 行 Go，四类资源 + N+1 + 3AZ + 排队曲线
production/app/main.go       生产版被测服务：4 个连接池槽位、每次查询 20ms
production/prometheus/       Prometheus v2.55.1 抓取配置（每 2 秒一次）
production/k6/load.js        k6 v0.57.0 开环定速脚本：20→240→20 QPS
production/model/main.go     容量模型 CLI：读峰值，按四类资源算节点数
production/run-remote.sh     在 Linux + Docker 上一键复现生产版
raw/                         本次实跑原始输出（Ubuntu 24.04.1，Docker 29.10.2）
```

## 原理版

```bash
docker run --rm -v "$PWD/principle":/w -w /w golang:1.27.1-bookworm go run main.go
```

真实输出见 `raw/principle.txt`。要点：峰值 3000 QPS × 1.2 = 3600 QPS；单节点安全容量 = 压测 1000 × 70% = 700 QPS；连接数资源先到瓶颈（需 7 台），单机房 N+1 = 8 台；跨 3AZ 系数 1.5，需求 5400 QPS，基础 10 台 + N+1 = 11 台。

## 生产版

前置：Linux、Docker，已拉取 `golang:1.27.1-bookworm`、`alpine:3.20`、`prom/prometheus:v2.55.1`、`grafana/k6:0.57.0`。

```bash
cd production
bash run-remote.sh
```

脚本做的事：启动 `order-svc`（连接池 4 × 20ms = 200 QPS 天花板）→ Prometheus 每 2 秒抓 `/metrics` → k6 以 20→240→20 QPS 开环压测 50 秒 → 用 PromQL 查峰值和 120 秒平均 → 把真实峰值喂给容量模型 CLI。

本次实跑结果（`raw/`）：

- Prometheus 峰值查询 `max_over_time((sum(rate(http_requests_total[10s])))[2m:2s])` = **236.125 QPS**；同一条时间点 `sum(rate(http_requests_total[120s]))` = **51.081 QPS**。
- k6：6119 个请求，4306 成功（70.37%）、1813 失败（29.62%）；P95 566.23ms；http_req_failed 29.62%。
- 容器峰值：CPU 8.98%、内存 9.98MiB / 256MiB。
- 容量模型（峰值 236 QPS）输出：瓶颈资源连接数，基础 3 台；单机房 + N+1 = 4 台；跨 3AZ 基础 4 台 + N+1 = 5 台。

### 数据说明（哪些是实测，哪些是外推）

- 连接数：200 QPS 来自服务真实配置 `make(chan struct{}, 4)` + `20ms`，用 Little 定律算出；实测成功峰值 167.44 QPS，与 200 天花板同量级。
- CPU：按峰值 236.125 QPS 时 `docker stats` 的 8.98% 外推到 70% 水位，约 1840 QPS（线性外推，只是量级；生产要用压测扫出真实拐点）。
- 内存：按峰值 9.98MiB、容器上限 256MiB 的 70% 外推，约 4088 QPS。
- 带宽/IOPS：响应约 138 B（844kB / 6119），按 1 Gbps 网卡粗算约 90 万 QPS，模型里填 900000 只表示“不是瓶颈”；本服务不写盘，**IOPS 未验证**，生产要用 `fio` / `iostat` 单独测。

## 浮动说明

- k6 吞吐受 1 vCPU 压测机影响，`dropped_iterations` 在本次为 381；换机器后峰值和延迟会变。
- 每次重跑要重启 Prometheus 容器（或用新的时间点查询），`time=` 参数必须落在本次压测时间窗内。
- 模型输出中的中文对齐以终端为准，数字是精确计算。
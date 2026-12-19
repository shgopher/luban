# 65.7-noisy-neighbor：噪声邻居与租户级可观测性

[65.7 噪声邻居与租户级可观测性](../../../v2/L4-组件与技术/65-多租户SaaS/65.7-噪声邻居与租户级可观测性.md) 的配套代码。分两层：

- `principle/`：纯 Go 离散事件仿真。8 个 worker 的共享池、3 家租户（t-001 突发，t-002 / t-003 平稳），对比「不隔离」与「每租户并发上限 + 入口限流」，按租户统计 QPS、503 超时、429 限流、P99 与成本占比。
- `prod/`：Go 指标服务 + Prometheus v2.55.1。`/metrics` 暴露带 `tenant` 标签的请求计数、延迟直方图、成本计数；Prometheus 每秒抓取，PromQL 按租户算 QPS、错误率、P99 与成本占比并评估三条告警规则；`/admin` 支持热切换租户配额开关（回滚）与高基数标签开关（反例）。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/65.7-noisy-neighbor`（go 1.24） |
| `principle/main.go` | 纯 Go 仿真：不隔离时 t-001 的 480 个突发把队列塞满，t-002 / t-003 各 5 个超时；限额后 t-002 / t-003 100% 成功、t-001 多出 400 个 429 |
| `prod/main.go` | 生产版：`-mode=serve` 启动 HTTP 服务（:18080），`-mode=load` 压测，`-mode=cardload` 高基数标签压测；共享 worker 池 8、排队 200ms 返回 503；每租户并发上限 + 令牌桶；`/metrics` 输出 `http_requests_total`、`http_request_duration_seconds_*`、`tenant_cost_cents_total` |
| `prod/prometheus.yml` `prod/rules.yml` | Prometheus 抓取配置（1s 间隔，抓取 `host.docker.internal:18080`）与三条按租户告警规则（P99、5xx 错误率、成本占比） |
| `prod/query.py` | 用 Prometheus HTTP API 按租户计算 QPS、错误率、P99、阶段成本与成本占比 |
| `run.sh` | 一键复现：原理版 + 编译一次服务二进制 + 启动服务与 Prometheus + 阶段 A/B 压测 + 高基数反例与回滚，结束时清理容器与临时目录 |
| `raw/00-env.txt` `raw/00-build.txt` | 环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / Prometheus 2.55.1）与编译检查（gofmt、go vet 均无输出） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-phaseA.txt` | 阶段 A（quota=off）Prometheus 查询结果与告警规则状态 |
| `raw/03-phaseB.txt` | 阶段 B（quota=on）Prometheus 查询结果、告警状态与 429 计数 |
| `raw/04-cardinality-rollback.txt` | 高基数反例（500 个 user 标签序列、TSDB 577 序列）与回滚输出 |

## 跑法

需要 Docker（镜像 `golang:1.27.1-bookworm`、`prom/prometheus:v2.55.1`；端口 127.0.0.1:18080 与 127.0.0.1:19090；结束时删除 `luban657-svc`、`luban657-prom` 与 `/tmp/luban657-shared`）：

```bash
./run.sh
# 回显写入 raw/00-env.txt … raw/04-cardinality-rollback.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

- 原理版：第一轮不隔离，t-001 480 个请求成功 308、超时 172、成本占比 98.1%；t-002 / t-003 各 8 个请求只有 3 个成功、5 个 503，P99 210ms。第二轮限额后 t-002 / t-003 8/8 成功、P99 30ms，t-001 成功 80、429 400 个。
- 生产版阶段 A（quota=off）：t-001 成功 QPS 189.2、成本占比 96.8%；t-002 / t-003 成功 QPS 约 3.0、错误率 13.9% / 19.5%；三家 P99 均约 299ms；三条告警（TenantP99TooHigh、TenantErrorRateHigh、TenantCostShareHigh）全部 firing。
- 生产版阶段 B（quota=on）：t-001 成功 QPS 8.9、非 200 占比 98.1%、429 累计 7254；t-002 / t-003 成功 QPS 约 4.9 / 4.8、错误率 0、P99 95ms / 64ms；成本占比 t-001 47.9%、另两家约 26%；三条告警全部 inactive。
- 高基数反例：打开 user 标签后 `/metrics` 出现 500 条 `tenant_user_requests_total` 序列，Prometheus TSDB head 序列数 577；关闭标签并 `quota=0` 后 `/admin` 返回 `quota=false userlabel=false`，服务仍存活。
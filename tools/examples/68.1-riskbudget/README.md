# 68.1-riskbudget：风控六段的静态时延预算

[68.1 风控系统架构](../../../v2/L4-组件与技术/68-风控/68.1-风控系统架构.md) 的配套代码：把参数校验、名单查询、实时特征、规则引擎、模型打分、决策与落库六段的 P99 直接相加，判断是否落在 100ms 预算内。

```bash
cd tools/examples/68.1-riskbudget
go run .
```

输出：

```text
参数校验           1 ms
名单查询           2 ms
实时特征           8 ms
规则引擎           5 ms
模型打分          25 ms
决策与落库          6 ms
合计 47 ms；预算 100 ms → 在预算内
```

`raw.txt` 是远程 Ubuntu 的 Docker 容器 `golang:1.27.1-bookworm`（`go1.27.1 linux/amd64`）运行的真实输出。这个静态加法只回答“数量级对不对”，不能直接当预算用；分布与分段 deadline 的对照见 `68.1-latency`。

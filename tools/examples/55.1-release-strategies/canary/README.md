# 55.1 自动金丝雀分析示例

对应正文：[55.1 发布策略](../../../../v2/L5-工程效能/55-发布与回滚/55.1-发布策略.md) 的「自动金丝雀分析」一节。

## 跑法

环境：Go 1.27.1 darwin/arm64。

```bash
cd tools/examples/55.1-release-strategies/canary
go run .
echo "exit=$?"
```

## 真实输出

```console
$ go run .
canary-bad         req=600   err=4.50% p95=140.0ms => ROLLBACK [错误率 4.50% > 基线 0.50% + 0.5pp 或 > 2%]
canary-ok          req=500   err=0.60% p95=126.0ms => PROMOTE  [错误率 0.60%（基线 0.50%），P95 比 1.05，样本充足]
canary-low-traffic req=120   err=0.83% p95=125.0ms => HOLD     [样本不足: 120 < 200，继续观察]
exit status 1
```

## 说明

- 基线：10000 请求、50 个错误（0.50%）、P95 120ms；阈值：最少 200 请求、错误率 ≤ 基线+0.5pp 且 ≤2%、P95 ≤ 基线 1.20 倍。
- 有一个场景返回 ROLLBACK 时程序退出码为 1；三个场景都会打印完再退出。
- 未验证边界：Argo Rollouts `AnalysisTemplate` / Flagger 未在 Kubernetes 集群实测。

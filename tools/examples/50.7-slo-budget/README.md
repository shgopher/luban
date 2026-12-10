# 50.7 SLO 与错误预算 · 示例包

对应章节：[50.7 SLO 与错误预算：SLI 口径、燃烧率、多窗口告警、预算策略](../../../v2/L4-组件与技术/50-可观测性/50.7-SLO与错误预算.md)

这个包回答两个问题：

1. **怎么算**：`budget/` 用四则运算算出错误预算、燃烧率、多窗口系数和单次故障的消耗；
2. **怎么上线**：`service/` + `prometheus/` 把 SLI 记录规则、三档多窗口告警真的跑在 Prometheus 3.5.0 上，并配 `promtool` 单测与一次触发/恢复演练。

## 目录

```text
50.7-slo-budget/
├── budget/main.go                 # 原理层：预算 / 燃烧率 / 系数计算器
├── service/main.go                # 结算服务：http_requests_total + /healthz + /admin/err
├── loadgen/main.go                # 压测器：200 rps 业务流量，可选灌健康检查
├── prometheus/
│   ├── prometheus.yml             # 抓取 2s（实验用），加载两份规则
│   ├── rules-recording.yml        # 10 条记录规则：5m/30m/1h/6h/3d 的分母与比值
│   ├── rules-burn.yml             # 3 条多窗口告警：P1 快烧 / P2 慢烧 / P3 趋势
│   ├── rules-burn-bad.yml         # 反例：5m + offset 5m 冒充 1h 14.4 倍
│   ├── rules-bad-denominator.yml  # 反例：分母没排除 /healthz
│   ├── rules_test.yml             # 正确规则：3 个用例（触发 / 不触发 / 自动恢复）
│   ├── bad_window_test.yml        # 旧写法：同一组数据预测其误报
│   └── denominator_test.yml       # 分母污染：20% 失败被稀释成 1.25%
└── scripts/experiment.sh          # 13 分钟演练：注入 100% 错误 → 恢复 → 记录状态
```

## 跑法

### 1. 原理层（不需要 Docker）

```bash
cd tools/examples/50.7-slo-budget
export GOCACHE="$PWD/.cache/gocache" GOMODCACHE="$PWD/.cache/gomodcache"
go run ./budget
```

输出四张表：预算表、燃烧率表、多窗口系数表、单次故障消耗。正文的预算表与燃烧率表就是它的原样输出。

### 2. 规则单测（只需要 Docker + promtool）

```bash
cd tools/examples/50.7-slo-budget/prometheus
docker run --rm -v "$PWD":/w -w /w --entrypoint promtool prom/prometheus:v3.5.0 \
  check rules rules-recording.yml rules-burn.yml
docker run --rm -v "$PWD":/w -w /w --entrypoint promtool prom/prometheus:v3.5.0 \
  test rules rules_test.yml bad_window_test.yml denominator_test.yml
```

三个测试文件断言的是**行为与数值**，不是「表达式能解析」：

- `rules_test.yml`：20% 错误率下 3 分钟 firing；12 分钟 2% 错误率下不响（`ratio1h = 0.004`）；故障恢复后 5 分钟窗口让告警复位；
- `bad_window_test.yml`：同一组「12 分钟 2%」数据，旧写法 72 分钟 firing；
- `denominator_test.yml`：健康检查进分母后，`ratio1h = 0.0125`，20% 支付失败也不响。

### 3. 真实演练（Prometheus 3.5.0）

```bash
cd tools/examples/50.7-slo-budget
./scripts/experiment.sh
```

时间线：T+0 起 200 rps + 0.2% 背景错误；T+2:00 注入 100% 错误；T+6:00 恢复；T+13:00 结束。全程每 30 秒采一次 `ratio1h`、`ratio5m` 与告警状态，写入 `.cache/experiment.log`；本次运行的完整日志存档在 `logs/experiment.log`。

## 实测结果（2026-12-09，macOS arm64）

环境：Go 1.27.1、Docker 29.9.2、`prom/prometheus:v3.5.0`。

```text
$ promtool check rules rules-recording.yml rules-burn.yml
Checking rules-recording.yml
  SUCCESS: 10 rules found

Checking rules-burn.yml
  SUCCESS: 3 rules found

$ promtool test rules rules_test.yml bad_window_test.yml denominator_test.yml
  SUCCESS
  SUCCESS
  SUCCESS
```

演练关键片段（完整日志见 `logs/experiment.log`，脚本每次运行会重写 `.cache/experiment.log`）：

```text
22:56:00 baseline                 ratio1h=0.0025 ratio5m=0.0024999999999999996 alert=inactive
22:58:00 burn                     ratio1h=0.09388495561504524 ratio5m=0.09388495561504524 alert=pending
23:00:30 burn                     ratio1h=0.5531905558408041 ratio5m=0.5531905558408041 alert=firing
23:02:01 recover                  ratio1h=0.6668533567217428 ratio5m=0.7986212536037418 alert=firing
23:07:02 recover                  ratio1h=0.35627507117675405 ratio5m=0.002063758389261745 alert=inactive
== 结束时三档告警的最终状态
slo-budget-burn CheckoutErrorBudgetBurnFast inactive ok
slo-budget-burn CheckoutErrorBudgetBurnSlow pending ok
slo-budget-burn CheckoutErrorBudgetBurnTrend pending ok
```

读法：注入后 3 分钟 P1 firing；恢复后 `ratio5m` 滚出故障段，`ratio1h` 仍有 35.6% 时告警已经 inactive——复位靠短窗口。慢烧/趋势档 pending 是窗口没满。

## 边界与说明

- 单副本 Prometheus、无 Alertmanager、无真实 IM / 电话通道；告警只验证到 Prometheus 的 firing / 恢复状态。
- 抓取间隔 2 秒是为了几分钟内看到效果；生产常用 15 秒，窗口与 `for` 要按抓取间隔放大。
- SLI 只覆盖 5xx 口径；延迟 SLI 需要另加直方图桶与「请求耗时 < 阈值」的分子。
- 演练里 `ratio6h` / `ratio3d` 因数据只有几分钟，处于「窗口未满」状态，慢烧/趋势档会 pending 但不会 firing；这正好是正文「窗口没满」那条边界。
- 12 分钟 2% 错误的案例是**典型场景（合成）**，数字与 `rules_test.yml` 同源；不是某次真实事故。

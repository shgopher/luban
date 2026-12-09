# Runbook：CheckoutErrorBudgetBurnFast（P1）

> 对应告警：`CheckoutErrorBudgetBurnFast`，owner：结算团队（on-call 轮值表 `#checkout-oncall`）。
> 验收标准：**没做过结算的人，照着这份文档 15 分钟内能止血**。只定位根因、不恢复用户，不算完成。
> 本文所有查询都在 `tools/examples/50.5-alerting/` 的演示栈里跑过，把 `localhost:9090` 换成你们的 Prometheus 地址即可。

## 1. 这条告警在说什么

结算接口的错误率同时满足两个条件：

- 1 小时窗口错误率 > **1.44%**（SLO 99.9%，燃烧率 14.4 倍）；
- 5 分钟窗口错误率 > **1.44%**（确认现在还在烧，不是一小时前的旧账）。

持续 2 分钟才发 P1。含义：**按当前速度约 2% 的月度错误预算会在 1 小时内被烧掉**。用户已经在失败，需要人现在处理；不是容量预警，不要只扩容了事。

## 2. 先确认三件事（90 秒内）

**① 错误率是真的吗，量级多大？**

```bash
q='sum(rate(http_requests_total{job="checkout",route="/checkout",code=~"5.."}[5m]))
   / sum(rate(http_requests_total{job="checkout",route="/checkout"}[5m]))'
curl -sG 'http://localhost:9090/api/v1/query' --data-urlencode "query=$q"
```

真实返回（演示栈，错误率注入 35% 时）：

```json
{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1796800000,"0.35252406509493667"]}]}}
```

35% 已经远超 1.44%：这不是毛刺，是持续性故障。

**② 三台实例是不是一起坏？**

```bash
q='sum by (instance) (rate(http_requests_total{job="checkout",route="/checkout",code=~"5.."}[5m]))'
curl -sG 'http://localhost:9090/api/v1/query' --data-urlencode "query=$q"
```

真实返回：

```text
c 3.3355928563278945
b 3.322147651006712
a 3.184553071969557
```

三台各约 3.2~3.3 个错误请求/秒，**分布均匀 = 共因故障**（依赖、配置、流量），不是单机问题。如果只有一台高，先看那台的日志与最近发布。

**③ 抓取目标是不是还活着？**

打开 `http://localhost:9090/targets`，确认 `checkout` job 三台都是 `UP`。如果这里有 `DOWN`，先按 `CheckoutInstanceDown` 处理，别在错误率上打转。

## 3. 止血（按顺序做，每步都能退）

| 顺序 | 动作 | 预期效果 | 风险 | 怎么退 |
|---|---|---|---|---|
| 1 | 回滚最近 30 分钟内的发布 | 若是发布引入，1–3 分钟内错误率回落 | 回滚会丢掉新功能；若故障与发布无关则无效 | 重新发布原版本 |
| 2 | 摘掉异常实例（仅单实例异常时） | 立即少一份错误流量 | 剩余实例压力上升，可能连锁 | 把实例加回负载均衡 |
| 3 | 入口限流（按用户/租户） | 保住核心用户，错误率不再扩大 | 误伤正常大客户 | 调回限流阈值 |
| 4 | 降级：关闭非核心校验/推荐 | 减少下游依赖调用，提升成功率 | 功能受损，需公告 | 打开开关 |

具体命令（注意：下面三条是**生产环境的示意命令，未在本机验证**；本文第 2 节查询与第 3 节的静默命令在演示栈里真实执行过）：

```bash
# 回滚：以发布系统为准，这里是示意
kubectl rollout undo deploy/checkout -n prod

# 摘实例：把 b 从 Service 摘掉（生产用 EndpointSlice / 负载均衡权重）
kubectl label pod -n prod -l app=checkout,instance=b drain=true

# 降级开关（应用内配置中心）
curl -X POST "$CONFIG_CENTER/flags/checkout.skip_risk_check" -d '{"value":true}'
```

止血完成后，用第 2 节的 ① 再查一次：5m 错误率回到 1.44% 以下，P1 会在几分钟内自动 resolved。**不要手动关告警**。

如果确认是已知维护导致的，才用静默，并且必须带过期时间：

```bash
docker exec <alertmanager容器> amtool --alertmanager.url=http://localhost:9093 \
  silence add --duration=30m --comment="发布窗口，已知 5xx 上升" \
  'alertname="CheckoutErrorBudgetBurnFast"'
```

## 4. 定位根因（止血之后再做）

按「错误码 → 依赖 → 实例 → 版本」四层看：

1. **错误码分布**：`sum by (code) (rate(http_requests_total{job="checkout",route="/checkout"}[5m]))`。全是 503 看依赖与限流；4xx 增多看调用方或鉴权。
2. **依赖 latency/error**：数据库与支付网关的错误率、连接池使用率。直接用看板 `Checkout / Dependencies`，不要一项项查。
3. **trace**：从失败样本的 exemplar 点进 trace，看卡在哪一跳（数据库等待、下游超时、GC 停顿）。
4. **版本与配置**：最近 1 小时的发布、配置变更、扩缩容事件。Alerts 面板里 `DatabaseDown` 若同时 active，先按数据库 runbook 处理，本告警会被抑制规则自动收敛。

## 5. 找谁、什么时候升级

- **owner**：结算团队（`#checkout-oncall`）。数据库相关同时拉 DBA（`#dba-oncall`）。
- **升级路径**：15 分钟未止血 → 升级到结算 TL；30 分钟未止血 → 升级到值班经理，并拉 SRE。
- **交接要求**：把已排除的假设、当前错误率、已做的止血动作写进事件频道置顶。
- **事后**：24 小时内补时间线与根因；如果这次没有告警而是用户先发现，必须补一条症状告警。

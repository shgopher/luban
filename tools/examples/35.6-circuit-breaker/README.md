# 35.6-circuit-breaker：三态熔断器 + 降级链 + SRE 概率公式

[35.6 熔断与降级](../../../v2/L3-质量属性/35-可用性/35.6-熔断与降级.md) 的配套代码。

```bash
cd tools/examples/35.6-circuit-breaker
go run .
```

四段输出，全部用虚拟时钟和固定输入，没有随机数，重跑逐字一致：

```text
=== ① 200 QPS，下游 2s–6s 全挂（窗口 1s / 阈值 50% / 最小 20 / 打开 1s） ===
方案             放行       快速失败       下游失败      P50      P99
无熔断          2000          0        800       8ms     300ms
有熔断          1204        796        103       8ms     300ms

状态迁移：
     2495ms →open
     3495ms open→half-open
     3495ms →open
     4495ms open→half-open
     4495ms →open
     5495ms open→half-open
     5495ms →open
     6495ms open→half-open
     6505ms half-open→closed（连续 3 次成功）

故障 4s 内打到下游的请求：无熔断 800 次，有熔断 103 次（约 7.8 倍），快速失败 697 次

=== ② 1 QPS，t=2s 只有一次偶发超时 ===
minRequests=0  打开=true  探测=3 拒绝=0  迁移：[ 2000ms →open  3000ms open→half-open  5000ms half-open→closed（连续 3 次成功）]
minRequests=20 打开=false 探测=0 拒绝=0

=== ③ 降级：推荐服务超时后返回什么 ===
正常                     items=耳机,键盘,显示器          degraded=false reason=""
下游超时+有旧缓存              items=耳机,键盘              degraded=true  reason="stale-cache"
下游超时+没有缓存              items=热销榜                degraded=true  reason="default"

=== ④ SRE 概率熔断公式：三组窗口代入 ===
成功/失败              失败桶          有成功桶              w       丢弃比例
95 / 5             5            40             1.45       0.0%
40 / 40（均匀）        40           40             1.10       0.0%
0 / 100            40           0              1.10      94.1%
```

## 四段分别在演示什么

| 段 | 演示 | 对应正文 |
|---|---|---|
| ① | 200 QPS、下游 2s–6s 全挂时，三态熔断器的放行 / 拒绝 / 延迟，以及完整状态迁移 | 可运行的熔断器、检测有多快 |
| ② | 1 QPS 只偶发一次超时，漏配 `minRequests` 会打开熔断并让后续请求变成探测 | 三态机、五个参数 |
| ③ | 推荐接口超时后的降级链：主调用 → 旧缓存 → 默认值，每一步都带 `degraded` 标记 | 降级、可运行的降级 |
| ④ | 把 onexmesh `pkg/resilience/breaker.go` 的公式逐行抄出来，代入三组窗口 | 概率熔断 |

## 代码里三个值得抄走的细节

1. **桶过期即清零**：`roll` 按 100ms 步进，把已经离开 1s 窗口的桶重置；窗口滑动不需要搬数据。
2. **半开只限并发，不限速率**：`halfInFlt` 只允许 1 个在途探测；探测一返回，下一个请求立刻可以成为新探测。示例里 6495ms 进入半开，6505ms 就连续成功了 3 次——想要更慢的恢复节奏，得在探测之间加间隔或走慢启动。
3. **闭合时清空窗口**：`b.buckets = [10]bucket{}`，否则故障期的高失败率会把刚闭合的熔断器立刻再次打开。

## 生成图用的分桶数据

```bash
cd tools/examples/35.6-circuit-breaker && go run . -csv > buckets.csv
python3 ../../../v2/L3-质量属性/35-可用性/assets/35.6/make-figures.py
```

`buckets.csv` 是 200 QPS 仿真按 100ms 聚合的放行 / 拒绝 / 下游失败计数；`detect-timeline.svg` 直接读它。三态图的参数、状态迁移时间点与正文、`raw.txt` 三处一致。

## 会漂的量

- 四段都是虚拟时钟 / 固定输入，不漂；`go run .` 连跑两次输出逐字相同。
- ④ 是对公式的复算，不是运行 onexmesh 本身（仓库依赖较多，本机没有构建）；`accept()` 的代码行号与公式取自 onexmesh 仓库快照。

## 边界

这是教学用的最小实现：单进程、熔断状态不跨实例共享、没有连接池与真实网络。生产用 Envoy、gRPC 或你们的服务框架时，参数判据与本节一致，但状态必须按实例 / 端点隔离，并接入指标与告警。

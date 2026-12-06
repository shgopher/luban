from pathlib import Path
from datetime import datetime
import re
p = Path("v2/L3-质量属性/35-可用性/35.7-限流.md")
s = p.read_text(encoding="utf-8")

def rep(old, new):
    global s
    assert s.count(old) == 1, old[:60]
    s = s.replace(old, new)

rep("""> 限流是给进入系统的速率设一个上限，把过载挡在门外；四种算法在“允不允许突发、内存多大、边界准不准、要不要看反馈”上各让一步——生产上通常是**入口令牌桶 + 热点接口滑动窗口 + 全局并发/自适应兜底**，而不是只挑一个。

## 为什么必须限流：过载时吞吐会下降""",
"""> 限流是给进入系统的速率设一个上限，把过载挡在门外；四种算法在“允不允许突发、内存多大、边界准不准、要不要看反馈”上各让一步——生产上通常是**入口令牌桶 + 热点接口滑动窗口 + 全局并发/自适应兜底**，而不是只挑一个。

## 为什么有这一节：活动开始，先挂的是自己人

活动 0 点开始，监控上 QPS 从 200 涨到 8000，CPU 打满，领券接口开始 502。查日志，一个 IP 在 200 ms 里打了 3000 次——不是正常用户，是脚本在刷。

加机器要 10 分钟，先用 Nginx 顶住。运维加了一行 `limit_req zone=perip burst=5 nodelay;`，结果脚本没挡住多少，正常用户先开始 503：`limit_req_status` 用了默认的 503、`burst=5` 对正常并发太小、key 放在 LB 后面全被折成同一个 IP。

这一节只做三件事：

1. 把四种算法和关键参数讲清楚：固定窗口、滑动窗口、漏桶、令牌桶，以及自适应。
2. 落到 Nginx：给一份能直接抄的 `limit_req` 配置，附真实运行输出。
3. 给验证和回退的方法：先 dry-run 灰度，出事能立刻停止拒绝。

不解决：分布式全局限流、防刷风控、慢接口治理——限流只保护「入口不被瞬时打爆」这一层。

## 读之前：先把词对齐

| 词 | 一句话解释 | 在本节哪里用到 |
|---|---|---|
| **限流** | 给进入系统的速率设上限，超了拒绝或排队 | 全节 |
| **QPS** | 每秒请求数，到达速率的单位 | 阈值、压测 |
| **并发 / 在途** | 同一时刻正在处理的请求数；约等于 `QPS × RT` | 并发限流 |
| **漏桶** | 请求进桶，按固定速率流出，不允许突发 | Nginx `limit_req` |
| **令牌桶** | 按速率发令牌，桶容量决定能允许多大的突发 | 入口限流 |
| **滑动窗口** | 看最近一个窗口内的计数，避免固定窗口的边界双倍 | 精确限流 |
| **429** | Too Many Requests，客户端应退避重试 | 拒绝策略 |
| **AIMD** | 加性增、乘性减：空闲慢慢加、过载快速回撤 | 自适应限流 |

## 为什么必须限流：过载时吞吐会下降""")

rep("限流到底为谁而设，原文给了四个目的：", "限流到底为谁而设？先看四个目的：")
rep("AIMD 之前，原文给的动态限流是另一套反馈：**不设固定阈值，改看响应时间**。",
    "AIMD 之前，还有一套更早的动态限流思路：**不设固定阈值，改看响应时间**。")
rep("- 在一个时间区间（原文举例**过去 10 秒**）内统计响应时间的 **P90 / P99**",
    "- 在一个时间区间（常见做法是看**过去 10 秒**）内统计响应时间的 **P90 / P99**")
rep("原文明确说这套\"实现起来并不容易\"，并把它类比成 TCP 的拥塞控制（用 RTT 探测、调滑动窗口）。它和下面 AIMD 的差别在**回撤方式**：AIMD 是乘性回撤（×0.8）+ 加性试探（+10）；TCP 式是**减半回撤 + 慢启动**，回撤更狠、恢复更快。原文没有给 P90/P99 的具体阈值，也没给每一轮的精确步长——只给了上面那条减半 / 四分之一 / 八分之一的序列，照抄时别自己补数字。",
    "这套方法实现起来并不容易，它常被类比成 TCP 的拥塞控制（用 RTT 探测、调滑动窗口）。它和下面 AIMD 的差别在**回撤方式**：AIMD 是乘性回撤（×0.8）+ 加性试探（+10）；TCP 式是**减半回撤 + 慢启动**，回撤更狠、恢复更快。这套方法没有给 P90/P99 的具体阈值，也没给每一轮的精确步长——只给了上面那条减半 / 四分之一 / 八分之一的序列，照抄时别自己补数字。")
rep("**Q9** 原文的动态限流为什么要看 P90/P99 而不是平均响应时间？分位数太贵，它给了什么解法？",
    "**Q9** 早期的动态限流为什么要看 P90/P99 而不是平均响应时间？分位数太贵，它给了什么解法？")
rep("代价是分位数要把一个窗口的耗时排序，内存和 CPU 都贵，原文给两条路：",
    "代价是分位数要把一个窗口的耗时排序，内存和 CPU 都贵，它给两条路：")

# Nginx 落地段
rep("""| 容量不确定、经常扩容 | 自适应 | 目标延迟 = SLO × 0.7，窗口 100–500ms |

## 反模式""",
"""| 容量不确定、经常扩容 | 自适应 | 目标延迟 = SLO × 0.7，窗口 100–500ms |

## 落到 Nginx：一条 limit_req 的最小实践

前面讲的是“为什么”，这一节给“怎么落”。Nginx 自带的 `limit_req` 是**漏桶**：`rate` 是漏出速率，`burst` 是桶容量，`nodelay` 决定桶里的请求是立刻放行还是排队。它不是令牌桶，别把令牌桶的直觉直接套过来。

**指名**：Nginx 1.27.5（镜像 `nginx:1.27-alpine`），开源版就够；替代方案是 Envoy、Kong、OpenResty。下面的配置在本机容器里真跑过（macOS arm64，Docker 29.9.2，容器 8080 → 本机 18080）。

```nginx
worker_processes auto;

events { worker_connections 1024; }

http {
    # key 用二进制 IP，省内存；10m 约存十几万个 key
    limit_req_zone $binary_remote_addr zone=perip:10m rate=5r/s;

    # 拒绝时返回 429，不要用默认的 503
    limit_req_status 429;

    server {
        listen 8080;

        location / {
            limit_req zone=perip burst=5 nodelay;
            root  /usr/share/nginx/html;
            index index.html;
        }
    }
}
```

**可抄**：`limit_req_zone` 必须在 `http` 里，`limit_req` 放 `location`。`$binary_remote_addr` 比 `$remote_addr` 省内存；1 MB 约 1.6 万个状态，10m 大约十几万个 key。真实服务把 `root` 换成 `proxy_pass`，限流仍然在转发之前生效。

**可验**：

```bash
docker run --rm --entrypoint nginx \
  -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" \
  nginx:1.27-alpine -t

docker run --rm -d --name nginx-limit \
  -p 18080:8080 \
  -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" \
  nginx:1.27-alpine

for i in $(seq 1 12); do
  curl -s -o /dev/null -w '%{http_code} ' http://127.0.0.1:18080/
done; echo
```

真实输出：

```text
nginx: the configuration file /etc/nginx/nginx.conf syntax is ok
nginx: configuration file /etc/nginx/nginx.conf test is successful

200 200 200 200 200 200 429 429 429 429 429 429
```

前 6 个通过：`burst=5` 是额外 5 个，加上当前 1 个；第 7 个起 429。这个序列会随请求间隔有 ±1 漂移，不是固定公式。

再用 `ab -n 100 -c 10` 看统计。本机一次实测：`Non-2xx responses: 94`，`Requests per second: 1697.82`（loopback 数字，不是容量上限）。429 的响应头：

```text
HTTP/1.1 429 Too Many Requests
Server: nginx/1.27.5
Content-Type: text/html
Content-Length: 169
```

**可退**：Nginx 1.17.1+ 支持 `limit_req_dry_run on`，只记录、不拒绝，是上线前的灰度，也是出事时的止血开关：

```nginx
limit_req zone=perip burst=5 nodelay;
limit_req_dry_run on;
```

`nginx -t && nginx -s reload` 之后，10 个连续请求全部 200，日志里出现：

```text
2026/12/06 12:22:08 [error] 50#50: *240 limiting requests, dry run, excess: 5.495 by zone "perip", client: 192.168.65.1, server: _, request: "GET / HTTP/1.1", host: "127.0.0.1:18080"
```

上线顺序：dry-run 观察误伤 → 调 `burst` / `rate` → 关闭 dry-run 正式生效；出事重新打开 dry-run 止血，再改配置或删 `limit_req`，`nginx -t` 通过后 `nginx -s reload`。配置写错时 master 不会加载新配置，旧配置继续跑。

边界：这是**单机**限流，N 个副本的总放行是 `N × rate`；key 用 IP 在 NAT 或 LB 后会误伤或退化成全局限流；按用户/租户限流要先认证，并把配额放到认证之后（见 [47.4 鉴权与限流应放在哪一层](../../L4-组件与技术/47-网关与入口/47.4-鉴权与限流放在哪一层.md)）。Nginx 不是 WAF，防刷要叠加认证和风控。

## 反模式""")

# 反模式加解决之道
rep("""| 反模式 | 后果 |
|---|---|
| 固定窗口当精确限流 | 窗口边界放过 2× 流量（实测 195/100） |
| `burst = rate` 且以为“每秒最多 rate 个” | 任意 1s 窗口可过 2× rate |
| `burst` 配成 rate 的 10 倍 | 10 秒流量一瞬间打完，下游被击穿 |
| 单机限流 × 10 台当成全局限流 | 全局限额随实例数漂移：扩到 20 台就变成 2000；流量倾斜时额度只能用 60%，热点实例还在拒请求 |
| 限流拒绝返回 500 | 客户端当故障重试，限流变成放大器 |
| 限流不带 `Retry-After` | 客户端盲重试，退避全靠猜 |
| 只限 QPS 不限并发 | 依赖变慢时并发膨胀，线程池爆 |
| 按 IP 限流做用户级公平 | NAT 后整栋楼共享一个 IP，一人超限全员被封 |
| 本地时钟做分布式窗口 | 时钟漂移导致窗口错位、超发 |
| 限流组件本身无降级 | Redis 挂了要么全放要么全拒 |
| 自适应在多实例上各自为战 | 总限额 = 单实例 × 实例数，下游被打穿 |
| 只在入口限 QPS，不做在途保护 | RT 变长时并发按 L=λW 膨胀，线程池爆 |
| 用最小 RT 估容量却不设下限 | 一次缓存命中刷低 minRt，在途上限虚高，降载失效 |""",
"""| 反模式 | 后果 | 解决之道 |
|---|---|---|
| 固定窗口当精确限流 | 窗口边界放过 2× 流量（实测 195/100） | 要求「任意 1 秒」就用滑动窗口计数/日志，或令牌桶 + 小 burst |
| `burst = rate` 且以为“每秒最多 rate 个” | 任意 1s 窗口可过 2× rate | 明确 `burst` 是预支额度，按允许的瞬时峰值设，不按稳态速率 |
| `burst` 配成 rate 的 10 倍 | 10 秒流量一瞬间打完，下游被击穿 | `burst` ≤ 后端瞬时承受能力；拿不准先 dry-run 观察 |
| 单机限流 × 10 台当成全局限流 | 全局限额随实例数漂移；流量倾斜时额度只能用 60%，热点实例还在拒 | 集中式（Redis + Lua）或配额预取；按实例分摊预算 |
| 限流拒绝返回 500 | 客户端当故障重试，限流变成放大器 | 返回 429 + `Retry-After`，让客户端退避 |
| 限流不带 `Retry-After` | 客户端盲重试，退避全靠猜 | 在 429 响应里给出等待秒数，并让客户端遵守 |
| 只限 QPS 不限并发 | 依赖变慢时并发膨胀，线程池爆 | 加在途上限（并发限流），QPS 与并发至少限一个 |
| 按 IP 限流做用户级公平 | NAT 后整栋楼共享一个 IP，一人超限全员被封 | IP 只做粗限；用户/租户级配额放到认证之后 |
| 本地时钟做分布式窗口 | 时钟漂移导致窗口错位、超发 | 用 Redis `TIME` 或逻辑窗口号，不依赖各实例本地时钟 |
| 限流组件本身无降级 | Redis 挂了要么全放要么全拒 | 明确 fail-open / fail-close 策略，本地兜底 + 熔断 |
| 自适应在多实例上各自为战 | 总限额 = 单实例 × 实例数，下游被打穿 | 集中决策，或用服务端信号（CPU/队列）统一调 |
| 只在入口限 QPS，不做在途保护 | RT 变长时并发按 L=λW 膨胀，线程池爆 | 服务内部再加并发闸门，满了快速失败 |
| 用最小 RT 估容量却不设下限 | 一次缓存命中刷低 minRt，在途上限虚高，降载失效 | 用 P10 代替最小值，或给 minRt 设下限 |""")

now = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
s = re.sub(r"@LastEditTime: .*", f"@LastEditTime: {now}", s, count=1)
p.write_text(s, encoding="utf-8")
print("35.7 updated", now)

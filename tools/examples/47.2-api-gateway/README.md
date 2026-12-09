# 47.2-api-gateway：APISIX / Kong / Envoy 上的认证、配额、超时与熔断

[47.2 API 网关](../../../v2/L4-组件与技术/47-网关与入口/47.2-API网关.md) 的配套实验。目标不是再写一个玩具网关，而是把正文里每一句判断落到真实组件上：

- APISIX 3.9.0：401 / 200 / 429 / 504 / 503 五次真实响应；
- 两个 APISIX 副本：本地计数放行 6 次，Redis 计数只放行 3 次；
- 停掉 Redis：共享配额路由返回 500，本地配额路由仍 200；
- Kong 3.7：同样的 401 / 200 / 429 / 504，外加 `Retry-After` 与默认重试放大；
- Envoy 1.31：401 与 429，以及 `filter_enforced` 不配就「只统计不拦截」的坑。

## 目录

```text
47.2-api-gateway/
├── docker-compose.yaml     # etcd + 2×APISIX + Redis + Kong + Envoy + Go 上游
├── apisix/config.yaml      # APISIX 最小配置
├── apisix/setup.sh         # 消费者 + 4 条路由（本地配额 / 共享配额 / 慢接口 / 熔断）
├── kong/kong.yml           # Kong DB-less 等价配置
├── envoy/envoy.yaml        # Envoy 静态配置（jwt_authn + local_ratelimit）
├── upstream/main.go        # 订单服务：200 / sleep 2s / 500
├── token/main.go           # 生成 alice / bob 的 HS256 JWT
├── verify.sh               # 一键复跑，输出正文引用的全部结果
└── README.md
```

## 跑法（Apple M1 / Docker Desktop 29.9.2 / Go 1.27.1）

```bash
cd tools/examples/47.2-api-gateway

# 1. 编译 Linux 上游并起环境
mkdir -p .cache
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o .cache/orderd ./upstream
docker compose up -d

# 2. 建消费者、路由（幂等，可重复跑）
bash apisix/setup.sh

# 3. 复跑全部实验
bash verify.sh
```

`GOARCH` 按机器改：Intel Mac 用 `amd64`，Linux 机器用本机架构。APISIX 首次启动约 20 秒；`setup.sh` 重跑会先删旧对象，顺带清掉本地配额计数。

## 实测输出（2026-12-09，Apple M1）

```text
## 版本
APISIX APISIX/3.9.0
Kong 3.7.1
Envoy .../1.31.10/Clean/RELEASE/BoringSSL

## 一、APISIX 单实例：401 / 200 / 429
no-token     401  {"message":"Missing JWT token in request"}
expired      401  {"message":"failed to verify jwt"}
valid[1]     200
valid[2]     200
valid[3]     200
upstream sees: {"consumer":"alice","path":"/order/1",...}
4th          429
X-RateLimit-Limit: 3
X-RateLimit-Remaining: 0
X-RateLimit-Reset: 55

## 二、APISIX：超时 504
slow         504  total=1.361633s

## 三、APISIX：熔断
fail[1..3]   500 500 500
fail[4]      503
{"error":"circuit open"}

## 四、两副本 + 本地计数
9080 200 / 200 / 200
9081 200 / 200 / 200
7th (9080)   429

## 五、两副本 + Redis 计数
shared 200 / 200 / 200
4th (9081)   429

## 六、Kong
no-key       401
valid 200 / 200 / 200
4th          429
Retry-After: 6
slow         504

## 七、Envoy
no-token     401  Jwt is missing
burst 100:   16 200 / 84 429
```

## 每一段在证明什么

| 段 | 证据 | 对应正文结论 |
|---|---|---|
| 一 | 无 token、过期 token、三次成功、第四次 429 | 认证先于配额，配额按 consumer 计 |
| 二 | 上游 2s、网关读超时 1s → 504 | 网关超时必须短于上游处理时间才能及时止损 |
| 三 | 连续 500 后 503，且不再打上游 | 熔断打开时网关自己拒绝 |
| 四 | 两个实例各放行 3 次 | 本地计数 → 实际配额 = 配置 × 副本数 |
| 五 | 两个实例共用一个窗口 | Redis 计数恢复全局语义 |
| 六 | Kong 401/429/504，429 带 Retry-After | 不同网关的错误响应头并不一致 |
| 七 | 401 与 84/100 的 429 | Envoy 限流需要 `filter_enabled` + `filter_enforced` |

## 数字会漂的部分

- 504 的 `time_total` 在 1.1–1.5s 之间浮动；它主要由 `read: 1s` 决定，多出来的部分是建连与调度。
- Kong 的 504 在 1.4–8.2s 之间浮动过，取决于容器 DNS/连接是否冷；正文只引用「设了 `retries: 0` 之后秒级返回」这一结论，不把它当精确延迟。
- Kong 的 `minute` 是自然分钟窗口，不是滑动窗口：第 4 次请求刚好跨过分钟边界时会落进新窗口而返回 200。上面记录的是窗口内的结果；`verify.sh` 单次运行若跨边界，可能看到 4 次 200。
- Envoy 突发 100 次的 200/429 比例随并发调度变化（本次 16/84，前一次 73/27）；确定的是 `max_tokens: 10`、`tokens_per_fill: 10`、`fill_interval: 1s` 这组参数。
- APISIX 首次请求可能 504：路由刚建、上游域名首次解析时，DNS 与建连都算在 `connect` 超时里。`setup.sh` 里 `connect` 已放宽到 5s。

## 清理

```bash
docker compose down -v
rm -rf .cache
```

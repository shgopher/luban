# 47.7 开放平台与 API 生态 · 实验包

对应正文：[47.7 开放平台与 API 生态（OAuth 授权 / Webhook / API 计费）](../../../v2/L4-组件与技术/47-网关与入口/47.7-开放平台与API生态.md)

一条命令复跑正文里的全部数字：

```bash
./verify.sh                     # 打印到终端
./verify.sh > REPORT-prod.txt   # 正文引用的就是这份输出
```

依赖：Go 1.22+、Docker（Keycloak 与 nginx 镜像本地已有或可拉）、`curl`、bash。
两个容器：`quay.io/keycloak/keycloak:25.0.6`（授权服务器）与 `nginx:1.28-alpine`（网关）。脚本结束时会把两个容器和 API 进程一起清掉，端口 8080/8081/8082/8083 会被释放。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/bill/main.go` | 原理版：阶梯计费 + 重试时间表，纯算术，`go run .` |
| `principle/pkce/main.go` | 原理版：PKCE 的最小内核（一次哈希 + 一次性 code），含 RFC 7636 附录 B 的固定向量 |
| `principle/hmac/main.go` | 原理版：验签四步（重算签名 / 常数时间比较 / 时间窗 / 事件去重） |
| `keycloak/realm-openapi.json` | realm 导入文件：PKCE 公共客户端、机密客户端、平台自省客户端、alice 用户 |
| `api/main.go` | 平台 API（:8082）：Bearer → introspection → 幂等建单，附 `/internal/stats` 对账端点 |
| `oauth/main.go` | 第三方视角：真走一遍授权码 + PKCE，再踩四条失败路径 |
| `webhook/main.go` | 平台侧投递 + 商家侧验签，同一进程两个角色，中间是真 HTTP（:8083） |
| `webhook/dlq.jsonl` | 死信队列（运行时生成）：每次运行先清空 |
| `gateway/nginx.conf` | 网关（:8081）：按 api key 限流、写计量需要的五个字段 |
| `gateway/api_access.log` | 网关访问日志（运行时生成），计量的唯一来源 |
| `loadgen/main.go` | 造真实流量：正常下单 / 超时重试 / 无 key / 突发被限流 |
| `meter/main.go` | 只读网关日志：三种口径 + 按 api key 归账 |
| `verify.sh` | 全流程编排，正文所有输出都由它产生 |
| `REPORT-prod.txt` | 本次正文引用的真实输出 |

## 规格

- Go `1.27.1` / darwin-arm64
- Keycloak `25.0.6`（`start-dev --import-realm`，管理员 `admin/admin-pass`，仅本机演示）
- nginx `1.28.3`（`nginx:1.28-alpine`）
- 令牌有效期 `accessTokenLifespan: 300` 秒；限流 `1 r/s`，`burst=2 nodelay`；时间窗 ±300 秒
- 计费单价：免费 100 万次；第二档每千次 0.20（100 万–1000 万）；第三档每千次 0.10（1000 万以上）

## 端口

| 端口 | 谁 | 说明 |
|---|---|---|
| 8080 | Keycloak | realm `openapi` |
| 8081 | nginx | 网关，第三方只能打这里 |
| 8082 | 平台 API | 直连用于对账，第三方不走这里 |
| 8083 | 商家 Webhook 接收端 | 平台投递目标 |

## 会漂的数字

- `code` 与令牌每次运行都不同（UUID / 随机 verifier），`code` 长度稳定在 110。
- `exp` 是绝对时间戳，随运行日期变化。
- 网关耗时 `0.0xx` 秒是容器转发开销，量级稳定、具体值不准。
- 限流的 429 出现在第 4、5 个请求，取决于 nginx 的 `1r/s burst=2` 窗口相位，偶尔会错开一位。
- `principle/pkce` 里的 challenge 是固定向量，可以离线复算：

```bash
printf '%s' 'dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk' \
  | openssl dgst -sha256 -binary | openssl base64 -A | tr '+/' '-_' | tr -d '='
# E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM
```

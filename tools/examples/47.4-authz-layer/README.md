# 47.4 鉴权与限流放在哪一层 · 实验包

对应正文：[47.4 鉴权与限流应放在哪一层](../../../v2/L4-组件与技术/47-网关与入口/47.4-鉴权与限流放在哪一层.md)

一条命令复跑正文里的全部数字：

```bash
./verify.sh              # 打印到终端
./verify.sh > REPORT-prod.txt   # 本次正文引用的就是这份输出
```

依赖：Docker（`nginx:1.27-alpine`、`alpine:3.20`）、Go 1.24+、`curl`。脚本自己建网络 `luban474`、起容器、跑完即删（`trap cleanup EXIT`），不污染本机。

## 目录

| 路径 | 是什么 |
|---|---|
| `nginx.conf` | 生产基线：`limit_req` 按 IP + `auth_request` 认证 + 身份透传；另有 `/wrong/` 故意把限流键设成「认证之后才有」的身份 |
| `nginx-hardened.conf` | 基线 + `error_page 500 502 504 = @auth_down`（认证不可用返回 503）+ `add_header Retry-After` |
| `nginx-dryrun.conf` | 基线 + `limit_req_dry_run on`（只记日志、不拒绝：灰度与止血） |
| `authsvc/main.go` | 认证服务：HS256 验签（只用标准库）、`/sign` 造令牌、`/mode` 故障开关、`/stats` 调用计数 |
| `backend/main.go` | 资源服务：资源级授权（`order-1` 属于 alice）+ 并发闸门（`GUARD`，满了立刻 429） |
| `bench/main.go` | 原理版：HS256 / ES256 本地验签、回环内省、缓存命中的单次成本测量 |
| `verify.sh` | 全部实验的复跑脚本 |
| `REPORT-prod.txt` | 本次正文引用的真实输出（`verify.sh` 生成） |

## 为什么是两个网络位置

Nginx、认证服务、订单服务都在自定义网络 `luban474` 里，用容器名互访（`auth474:8181`、`backend474:8082`）。**不要改回 `host.docker.internal`**：Docker Desktop 会把它优先解析成 IPv6，`proxy_pass` 静态解析到 IPv6 而 Go 服务只听 IPv4 时，会看到 `upstream temporarily disabled` 然后整条请求 500——这个坑在正文「失败路径」里也是同一类问题的另一面。

## 规格（正文引用的一致性锚点）

- Nginx `1.27.5`（镜像 `nginx:1.27-alpine`）
- Go `1.27.1` / darwin-arm64（`bench` 在本机跑；`authsvc`、`backend` 交叉编译成 linux 静态二进制塞进 alpine）
- 网关粗限流：`rate=5r/s`、`burst=5`、`limit_req_status 429`
- 错误示范：`limit_req_zone $http_x_user_id ... rate=1r/s burst=2`
- 认证子请求超时：`proxy_connect_timeout 1s`、`proxy_read_timeout 1s`
- 并发闸门：`GUARD=20`（正文为了在几百并发里看出 429，特意压小）

## 会漂的数字

- `bench` 的纳秒/微秒随机器与负载浮动（同机多次跑：HS256 0.87–0.94µs，ES256 58–60µs，回环内省 35–40µs）。量级与结论稳定，绝对值别当基准。
- 限流窗口类的「第几个开始 429」会随请求间隔漂 ±1：连打 12 次得到 `200×6 + 429×6`，是 `burst=5`（额外 5 个）加当前这 1 个的效果，不是固定公式。
- 并发闸门那次 `50 / 150` 的分布取决于 xargs 调度与 300ms 的人为延迟；`served + busy_429 = 200` 这个恒等式是稳的。

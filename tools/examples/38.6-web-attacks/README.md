# 38.6 常见攻击：可复跑的原理版与生产版

本目录对应 [38.6 常见攻击](../../v2/L3-质量属性/38-安全/38.6-常见攻击.md)。两层演示都只用 Go 标准库，不装数据库、不拉中间件；所有回显来自本机实际执行，保存在 `raw/`。

## 环境

- 本机实测：`go version go1.27.1 darwin/arm64`，`OpenSSL 4.0.3`（只在手工算签名时需要）。
- 服务只绑 `127.0.0.1:18086`；本机 curl 一律加 `--noproxy '*'`，避免代理干扰。
- 不创建、不删除远程对象。示例里的 nonce 存在内存，进程退出即消失。

## 原理版：一个 Go 文件看完六类判断

```sh
cd tools/examples/38.6-web-attacks
GO111MODULE=off go run ./principle
```

`principle/main.go` 用纯函数把六类攻击的「错写法 / 对写法」并排打印；输出见 `raw/principle.txt`。它不启动服务，只回答「判据长什么样」。

## 生产版：真实 HTTP 服务 + curl 失败路径

```sh
cd tools/examples/38.6-web-attacks
GO111MODULE=off go run ./production
```

另开一个终端调用（下面每条都能直接复制）：

```sh
B=http://127.0.0.1:18086

# XSS：输出编码
curl --noproxy '*' -sS -G --data-urlencode 'text=<script>alert(1)</script>' "$B/comment" -w '\nHTTP %{http_code}\n'

# CSRF：坏 Origin / 坏 token / 正常
curl --noproxy '*' -sS -X POST -H 'Origin: https://evil.com' -b 'csrf=t1' -d 'csrf=t1' "$B/transfer" -w '\nHTTP %{http_code}\n'
curl --noproxy '*' -sS -X POST -H 'Origin: https://app.example.com' -b 'csrf=t1' -d 'csrf=t2' "$B/transfer" -w '\nHTTP %{http_code}\n'
curl --noproxy '*' -sS -X POST -H 'Origin: https://app.example.com' -b 'csrf=t1' -d 'csrf=t1' "$B/transfer" -w '\nHTTP %{http_code}\n'

# SSRF：内网地址 / userinfo / 白名单域名
curl --noproxy '*' -sS -G --data-urlencode 'url=http://169.254.169.254/latest/meta-data/' "$B/fetch" -w '\nHTTP %{http_code}\n'
curl --noproxy '*' -sS -G --data-urlencode 'url=http://evil.com@10.0.0.5/admin' "$B/fetch" -w '\nHTTP %{http_code}\n'
curl --noproxy '*' -sS -G --data-urlencode 'url=https://api.partner.com/v1/orders' "$B/fetch" -w '\nHTTP %{http_code}\n'

# 越权：换一个 user 参数
curl --noproxy '*' -sS "$B/orders/1?user=u-99" -w '\nHTTP %{http_code}\n'
curl --noproxy '*' -sS "$B/orders/1?user=u-42" -w '\nHTTP %{http_code}\n'

# 重放：/pay-demo 只生成一组请求头，不参与鉴权；同一组头发两次
curl --noproxy '*' -sS "$B/pay-demo"
```

完整逐条回显见 `raw/production.txt`。关键结果：坏 Origin / 坏 token / 内网地址 / userinfo / 越权都是 `403`，重放第二次是 `409`，正常路径都是 `200`。

## 可退开关

```sh
ATTACK_DEMO_MODE=observe GO111MODULE=off go run ./production
```

观察模式只告警不拦截，例如同一个内网地址返回 `WARN(observe) 目标不在出网白名单` + `HTTP 200`（见 `raw/production.txt` 末尾）。它只用于灰度排查，**不能当长期兜底**：观察期间必须有人每天看告警，收敛后改回默认的 `block`。

## 边界

- 生产版用内存 `map[string]bool` 存 nonce，进程重启即清空；真实系统要用 Redis 或数据库，并按「2 × 时间窗」设置 TTL。
- 生产版没有接真实数据库。SQL 参数化在正文用 GORM 的 `db.Where("name = ?", name)` 展示；代码里不写死数据库地址，避免示例依赖外部组件。
- `/fetch` 只做校验、不真实出网，避免把演示变成真正的 SSRF 探针。
- 签名密钥 `k-123` 写在示例代码里只为可复跑；生产必须放密钥管理服务，并做轮换。

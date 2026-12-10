# 49-overview：一次请求要过五关

对应正文：`v2/L4-组件与技术/49-身份与访问管理/0-概论.md`

两层演示合在一个目录里：

| 目录 | 层 | 跑法 | 依赖 |
|---|---|---|---|
| `.`（`main.go`） | 原理版：五关的最小实现 | `go run .` | 只要 Go，1.21+ |
| `rs/` | 生产版：接真实 Keycloak 的资源服务器 | `bash verify.sh` | Docker + Go + curl + python3 |

## 原理版

```text
go run .
```

它自己造一个令牌，然后拿 6 个请求依次撞五关，打印每个请求死在哪一关；最后测 10 万次验签的耗时。
用 HMAC（对称签名）是为了不引入密钥分发，生产上用的是非对称签名（见 `rs/`）。

## 生产版

需要 Keycloak 25.0.6：

```text
docker run -d --rm --name kc49o -p 18090:8080 \
  -e KEYCLOAK_ADMIN=admin -e KEYCLOAK_ADMIN_PASSWORD=admin \
  quay.io/keycloak/keycloak:25.0.6 start-dev --http-port 8080
```

等 `http://127.0.0.1:18090/realms/master/.well-known/openid-configuration` 返回 200（约 10–15 秒）后：

```text
bash verify.sh
```

脚本会建 realm `iam-demo`、客户端 `billing`、角色 `order-reader`、用户 `alice`，然后跑 7 步：
正常放行、越权 403、停用 401、踢下线 401、删号 401、权威源不可用 503、两种关卡的耗时对比。
每一步都打真实输出，正文粘贴的就是这一段。

## 会漂的数

`verify.sh` 里的耗时随机器负载变化，本机（Apple Silicon）实测区间：

- 纯验签 RS256：40–50 µs
- 拉一次 discovery + JWKS：6–10 ms（本机回环）
- 查一次权威源（`GET /users?username=alice`）：4–5 ms
- 原理版 HMAC 验签：1.3–1.5 µs

正文写区间，不写单次值。其余输出（HTTP 码、哪一关、角色列表）是确定性的。

## 清理

```text
docker rm -f kc49o
```

`setup.sh` 每次都会先删同名 realm，所以重复跑不会残留脏数据。

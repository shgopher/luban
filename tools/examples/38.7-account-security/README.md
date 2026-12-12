# 38.7-account-security：三份可跑证据

[38.7 账号安全：撞库、暴力破解、验证码、防盗号](../../../v2/L3-质量属性/38-安全/38.7-账号安全.md) 的配套代码。目录分三层：

| 目录 | 对应正文 | 跑法 | 依赖 |
|---|---|---|---|
| `concepts/` | 四个概念节里的 5–10 行片段 | `cd concepts && go run .` | 仅标准库 |
| `ledger/` | 「原理版：一张能跑的账本」内嵌代码 | `cd ledger && go run .` | 仅标准库 |
| `production/` | 「生产版：Go + Redis 7.4」 | 先起 Redis，再 `cd production && go run .` | Redis 7.4 + go-redis v9.7.3 |

环境：go1.27.1 darwin/arm64，macOS 15.x，Docker 29.9.2，Redis 7.4.12（镜像 `docker.m.daocloud.io/library/redis:7.4-alpine`）。全部回显在 `raw.txt`。

## 1. 起 Redis（只映射本机端口）

```bash
docker run -d --name luban387-redis -p 16379:6379 \
  docker.m.daocloud.io/library/redis:7.4-alpine
docker exec luban387-redis redis-server --version
```

## 2. 跑原理版

`concepts/main.go` 把正文四段片段收在一个 `main` 里：6 位密码 1000 次/秒要 12.6 天；3 个账号各试一次只能成功 1 个且失败计数停在 1；退避 2/3/5/20 次分别是 `0s / 1s / 4s / 1h`；验证码第一次 `true`、重放 `false`；Cookie 带齐 `HttpOnly; Secure; SameSite=Lax`。

`ledger/main.go` 与正文内嵌代码是同一份，输出逐行一致。六个小节分别对应：密码空间、锁定 DoS、撞库分摊、验证码位数与话费、不可能旅行、MFA 覆盖率。改 `reuseRate`、`days`、`smsCost` 就能重算——要核对的是算法，不是背结果。

## 3. 跑生产版

```bash
cd production && go run .
# 依赖故障路径：
MODE=healthcheck REDIS_ADDR=127.0.0.1:1 go run .
# 关闭限流（误伤排查用）：
LIMIT_ENABLED=false go run .
```

程序在 `127.0.0.1:18087` 起真实 HTTP 服务，用 `http.Client` 自测后退出。它做四件事：

1. **三维失败计数**：账号 / IP / 设备的 Redis key 独立 `INCR`，第一次访问时 `EXPIRE 300s`。检查只读不写，失败才 `markFail`，正常请求不会被算成失败。
2. **指数退避**：失败第 3 次起 `1s、2s、4s……` 封顶 1 小时；第 6 次失败返回 `429` 并带 `retry_after_seconds: 8`。
3. **一次性短信码**：`SetNX(key, code, 300s)` 存，登录用 `GetDel` 取出即作废；同一码第二次返回 `401 {"error":"code replay"}`。
4. **失败显性化**：Redis 不可用时 `/health` 返回 500，登录接口返回 500，不伪装成功；`LIMIT_ENABLED=false` 是可退开关。

短信码由 TOTP 算法按当前 30 秒窗口生成，每次运行都不同；正文回显里的 `"code":"503994"` 只是其中一次。核对 `200 / 401 / 429 / 500` 与错误文本即可。

## 4. 边界（别直接上线）

- `INCR` + `EXPIRE` 两步不是原子操作，极端并发下窗口可能多活几秒；生产改 Lua 脚本或 `SET ... EX ... NX` 加重置。
- TOTP 没做 ±1 时间窗容忍，手机与服务器时钟偏差大时会误拒。
- 密码校验用固定值 `correct-horse` 代替，真实系统应换成 `argon2id` / `bcrypt` 校验。
- 演示脚本会删除自己写下的 `sms:13800000000:login` 与三个 `login:fail:*` key；不碰其它数据。

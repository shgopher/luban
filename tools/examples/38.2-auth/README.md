# 38.2-auth：认证的四个词，四个可跑的演示

[38.2 认证](../../../v2/L3-质量属性/38-安全/38.2-认证.md) 的配套代码。四个 `main` 包分别对应 Session、JWT、OAuth2、OIDC，全部只用标准库，`go run` 直接出结果。

```bash
cd tools/examples/38.2-auth
go run ./session   # 会话固定、撤销、改角色、空闲过期
go run ./jwt       # alg:none、篡改载荷、过期、RS256→HS256
go run ./oauth     # redirect_uri 精确匹配、PKCE、code 重放、scope
go run ./oidc      # id_token 六项检查、access_token 不是身份
```

环境：go1.27.1 darwin/arm64，Apple M1，macOS 15.6。

## 一、session：sid 是不透明号码牌

`Session` 结构体里存 `User/Role/Created/LastSeen/CSRFToken`，客户端只拿到 128 位随机 `sid`。三个细节值得抄：

- `login` 先 `delete(s.m, old)` 再发新 `sid`：会话固定防御，攻击者事先植入的 `sid` 立即作废。
- Cookie 带 `HttpOnly + Secure + SameSite=Lax`，JS 读不到，跨站 POST 不带。
- 绝对过期 1h 与空闲过期 15min 同时存在，登出直接删键。

输出里 `sid` 是随机串，每次运行都不同；要核对的是 `false`/`true` 与错误文本。

## 二、jwt：验签逻辑不能被令牌自己控制

`verifyWeak` 相信 `header.alg`，遇到 `none` 直接放行；`verifySafe` 把算法白名单写死，并用 `hmac.Equal` 做常量时间比较。第二段演示 RS256→HS256：验签方按 header 选算法，攻击者拿公开的 RSA 公钥当 HMAC 密钥签名，`verifyRSAWeak` 接受。

两个 `verifyRSA*` 里的 RS256 分支省略了真正的 RSA 验签，只保留“按 header 分派”这一处缺陷，方便对照。

## 三、oauth：PKCE 把授权码变成一次性提货单

授权码不再是“谁捡到谁用”：`exchange` 要求 `S256(verifier) == challenge`，并校验 `redirect_uri` 与授权时逐字节一致、code 只能换一次。输出里三条 `redirect_uri` 分别是被接受、后缀伪装被拒、路径穿越被拒。

## 四、oidc：id_token 是身份，access_token 是通行证

`verifyIDToken` 的检查顺序固定为 算法 → 签名 → iss → aud → exp → nonce；五个用例覆盖正常、串应用、过期、nonce 被换、alg:none。最后一段说明 `access_token` 是不透明串，身份信息要经 UserInfo 端点按令牌查。

真实输出见各节 README 或直接 `go run`。

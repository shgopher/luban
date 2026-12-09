# 49.2-sso：Keycloak + Go RP，按 kid 缓存的 JWKS

[49.2 单点登录](../../../v2/L4-组件与技术/49-身份与访问管理/49.2-单点登录.md) 的生产版配套示例：真实 Keycloak 25.0.6 签发 `id_token`，Go 写的 RP（Relying Party，依赖方）通过 OIDC discovery 取 `jwks_uri`，按 `kid` 缓存公钥，并处理三条失败路径。

```bash
# 1) 起一个开发模式 Keycloak（只用于本机，不能上生产）
curl -LO https://github.com/keycloak/keycloak/releases/download/25.0.6/keycloak-25.0.6.zip
unzip keycloak-25.0.6.zip
KEYCLOAK_ADMIN=admin KEYCLOAK_ADMIN_PASSWORD=admin \
  keycloak-25.0.6/bin/kc.sh start-dev --http-port 18080

# 2) 另开一个终端
cd tools/examples/49.2-sso
bash verify.sh          # Keycloak 25.0.6 + Java 21 + Go 1.21+ + python3
```

`verify.sh` 会删除并重建 `sso-demo` realm，别把它指向有数据的实例。

文件：

| 文件 | 内容 |
|---|---|
| `setup.sh` | 建 realm `sso-demo`、public client `billing`（PKCE S256）、用户 `alice` |
| `pkce.sh` | 真实授权码 + PKCE：登录页表单 → 回调 `code` → 换 `id_token`；再重放一次 code |
| `rp/keyset.go` | JWKS 缓存：discovery、按 `kid` 建索引、TTL、未知 kid 强制刷新、失败保留旧键 |
| `rp/verify.go` | 验签 + `iss` / `aud` / `azp` / `exp` / `iat` / `nonce` 校验 |
| `rp/demo.go` | 演示编排：轮换密钥、取 token、三种失败路径；不属于 RP 核心 |
| `rp/main_test.go` | 假 IdP 单测：轮换刷新、JWKS 故障沿用旧键、坏 alg / aud / nonce / exp |
| `verify.sh` | 一键跑上面全部场景并打印真实输出 |

## 实测输出（2026-12-09，本机 macOS / Keycloak 25.0.6 / Go 1.27.1）

授权码 + PKCE 与 RP 验签：

```text
PKCE challenge=7kRy42hOwyaP52EruMs_bW70rK06TQDj0LsTnaudsRs
回调拿到的 state=st-49-2，code 长度=110
同一 code 第二次兑换（预期失败）：
{"error":"invalid_grant","error_description":"Code not valid"} http=400
id_token 1103 字节，kid=CO0F7UL2pDBbt0ufL-S_6W7Zeg8K8q3c3C2pPxKGBHA，expires_in=300s

验签通过：kid=CO0F7UL2pDBbt0ufL-S_6W7Zeg8K8q3c3C2pPxKGBHA
  iss=http://127.0.0.1:18080/realms/sso-demo  aud=[billing]  azp=billing
  sub=e70e3a9b-e5d4-4448-af93-caf8f09c0dba  sid=e75ac236-a4e8-498c-b195-1bde18bcdf5f  nonce="n-49-2"
缓存：1 把公钥，已拉取 1 次，缓存年龄 0s
```

只按 TTL 缓存、不处理未知 `kid` 的 RP：

```text
3) 轮换完成：新 token 的 kid=Bz7Y5mFrvyJd8B-28m9K2vcg2KQ87KAq3mfMYM6pyz0（旧 kid=CO0F7UL2pDBbt0ufL-S_6W7Zeg8K8q3c3C2pPxKGBHA）
4) 校验 token2（naive：只按 TTL 缓存，未知 kid 直接拒绝）
   ❌ 401：未知 kid "Bz7Y5mFrvyJd8B-28m9K2vcg2KQ87KAq3mfMYM6pyz0"（naive：只按 TTL 缓存，不刷新）
5) 旧 token1 仍通过：已经签发的会话不受影响，坏的是新登录
```

未知 `kid` 触发一次刷新：

```text
1) 冷启动：JWKS 拉取 1 次，缓存 2 把公钥
4) 校验 token2：本地缓存未命中 → 强制刷新一次 JWKS
5) 校验 token2 → 通过；JWKS 拉取次数 1 → 2
6) 再验 token1（旧 kid）→ 通过（旧键仍在缓存与 JWKS 里）
```

JWKS 端点挂掉（缓存过期后继续用旧键）：

```text
[keyset] JWKS 刷新失败（Get "http://127.0.0.1:1/certs": dial tcp 127.0.0.1:1: connect: connection refused），继续使用 4 秒前的缓存
3) 刷新失败，但旧键继续验签 → 通过；JWKS 拉取次数仍为 1（没有清空缓存）
```

冷启动 + JWKS 不可用（fail-closed，退出码 1）：

```text
1) 冷启动，直接指向不可用的 JWKS 端点（无任何缓存可用）
2) 启动失败：首次拉取 JWKS: Get "http://127.0.0.1:1/certs": dial tcp 127.0.0.1:1: connect: connection refused
3) 拒绝放行（fail-closed）
```

代价（本机回环，数字会漂）：

```text
verify 次数=5000，平均 33.999µs/次
JWKS 拉取次数=20，平均 1.011831ms/次（本机回环）
比值：一次 JWKS 拉取 ≈ 29 次本地验签
```

## 轮换密钥是怎么做的

Keycloak 官方做法是**新建一把优先级更高的 RS256 键**，旧键继续留在 JWKS 里，等所有旧 token / SSO Cookie 过期后再删。`rp/demo.go` 的 `rotate()` 就是这条路径：

1. `GET /admin/realms/{realm}` 拿 realm 的 UUID；
2. `GET /admin/realms/{realm}/keys` 算出当前活动 RSA/RS256 键的最高优先级；
3. `POST /admin/realms/{realm}/components` 建一个 `rsa-generated` 组件，优先级 `最高 + 100`，`algorithm=RS256`。

对应官方说明：[Configuring realm keys（Keycloak 25 Server Administration Guide）](https://www.keycloak.org/docs/25.0.6/server_admin/#_rotating_keys)、[Signing key rollover in the Microsoft identity platform](https://learn.microsoft.com/en-us/entra/identity-platform/signing-key-rollover)。

## 边界

- `start-dev` + H2 只适合演示；生产用 `start` + PostgreSQL，并按发布的 Keycloak 版本文档配置。
- `pkce.sh` 用 `127.0.0.1:18080` 和 `localhost:18081` 回调；换地址要同时改 `setup.sh` 的 `redirectUris` 与 `pkce.sh` 的 `REDIRECT_URI`。
- `demo` / `naive` 模式为了自动取 token 用了密码模式（password grant）；浏览器里的真实登录走 `pkce.sh` 的授权码 + PKCE。密码模式没有 `nonce`，所以 `-nonce` 只在验 PKCE token 时传。
- `stale` / `cold` 用 `http://127.0.0.1:1/certs` 模拟 JWKS 不可用，这是确定性的连接拒绝；换成真停机也会走同一条代码路径，但错误文本会不同。
- 单测用 `httptest` 假 IdP 覆盖逻辑；真实 Keycloak 覆盖协议与密钥轮换，两者不能互相替代。

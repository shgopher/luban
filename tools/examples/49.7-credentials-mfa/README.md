# 49.7 凭证存储与多因素认证示例

本目录是 [49.7 凭证存储与多因素认证](../../../v2/L4-组件与技术/49-身份与访问管理/49.7-凭证存储与多因素认证.md) 的可复现示例，全部为本地真实输出，未连接真实 IdP/LDAP/SCIM 服务。

## 内容

- `main.go`：Go 口令哈希（Argon2id m=19456,t=2,p=1；bcrypt cost 10/12；PBKDF2-SHA256 600000）、RFC 6238 TOTP 向量与窗口校验、WebAuthn 断言 ECDSA P-256 验签仿真（含错误 challenge/origin/rpId/signCount 分支）。
- `raw.txt`：`go run . > raw.txt` 的真实输出（Go 1.27.1，`golang.org/x/crypto v0.43.0`）。
- `oauth_demo/main.go`、`run_oauth.sh`、`raw_oauth.txt`：本地最小 OAuth2 授权服务器仿真，真实 HTTP 验证 `client_credentials`（正确/错误 secret、无 token 401）与 RFC 8628 device_code 流程（authorization_pending → 用户批准 → 换 token → 重复兑换 invalid_grant）。

## 复现

```bash
cd tools/examples/49.7-credentials-mfa
go run . > raw.txt
./run_oauth.sh > raw_oauth.txt
```

依赖 Go 与 `golang.org/x/crypto`（`go.mod` 已锁定）；默认 GOPROXY 可用 goproxy.cn。

## 边界

- WebAuthn 为服务端签名/校验逻辑仿真，未跑浏览器注册/登录 ceremony、未解析 CBOR attestation；生产请用成熟 WebAuthn 库并用真实认证器验证。
- OAuth2 为本地最小授权服务器仿真，不是 Keycloak/Okta；仅验证客户端凭证与设备流协议形状与错误码。
- SCIM/LDAP 在正文中只给协议形状与字段说明，未在本机部署 SCIM/LDAP 服务实测。

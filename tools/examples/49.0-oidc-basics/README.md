# 49.0 OIDC 上手：授权码流程与令牌 · 示例区

对应正文：[49.0 OIDC 上手：授权码流程与令牌](../../../v2/L4-组件与技术/49-身份与访问管理/49.0-OIDC上手.md)。

所有回显来自一台 Ubuntu 24.04.1 LTS / x86_64 的远程 Linux 服务器（root 用户提供），Docker 29.10.2，Go 1.27.1（`/opt/go1.27.1/bin/go`），镜像钉死 `quay.io/keycloak/keycloak:25.0.6`。`raw.txt` 是那台机器上真实执行的逐条命令与回显，时间戳、令牌长度、code、UUID 保留原样。

## 目录

| 文件 | 作用 |
|---|---|
| `principle/main.go` | 原理版：不用 Keycloak，标准库起一个迷你 IdP，演示「浏览器拿 code、后端换凭证、code 一次性、state 防 CSRF」，`go run .` 即可 |
| `setup.sh` | 连：在 Keycloak 上建 realm `oidc-demo`、机密客户端 `webapp`、用户 `alice`，并打印 discovery 四个端点 |
| `verify.go` | 验：拉 JWKS、按 `kid` 挑公钥、RS256 验 `id_token`、核 `iss`/`aud`/`exp`/`nonce` |
| `fail.sh` | 四条失败路径：code 重放、client_secret 错、redirect_uri 不匹配、篡改 id_token |
| `raw.txt` | 装起连验退全流程 + 四条失败路径的真实回显 |
| `run.sh` | 一键入口：`up` 起环境 / `demo` 建数据 / `down` 清理 |

## 复跑（需一台有 Docker 的 Linux 机器）

```bash
# 1. 起环境（端口绑回环；start-dev 首次启动 1-3 分钟）
bash run.sh up

# 2. 建 realm/client/user
bash setup.sh

# 3. 验 id_token（先按正文用 curl 换到 tokens.json，放到本目录）
/opt/go1.27.1/bin/go run verify.go

# 4. 失败路径
bash fail.sh

# 5. 退
bash run.sh down
```

## 浮动说明

以下数值每次运行会变，正文只引用结构、状态码与结论，不引用绝对值：

- `code`、`session_state`、`sub`、`sid`、`jti`、`kid`、令牌正文：每次登录都不同。
- `expires_in`：实测 299s（Keycloak 默认 5 分钟访问令牌）；改 realm 配置会变。
- 启动耗时：本机实测 109.654s（共享服务器 1 vCPU / 1.9G）；独享机器会快得多。
- 失败路径 C 的报错：用**没被用过的 code** 且 redirect_uri 不匹配时，Keycloak 回 `"Incorrect redirect_uri"`；若 code 已被兑换过，回 `"Code not valid"`。`raw.txt` 里保留了两次实测的原文。
- 原理版 `principle/main.go` 的 `state`、`code` 是随机串，每次不同；结论（第二次兑换 HTTP 400）不变。

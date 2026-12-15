# 13.4 密钥与凭证管理：示例区

对应节：[13.4 密钥与凭证管理](../../v2/L0-运行时底座/13-基础设施安全/13.4-密钥与凭证管理.md)

本目录给两层可复跑证据：

- 原理版：`main.go`，Go 标准库模拟 10 个客户端在轮换瞬间的缓存状态，算出单密钥与双密钥的失败次数。
- 生产版：`app-policy.hcl` / `other-only-policy.hcl` + Vault 1.18.3，在 Linux 主机上验证短期令牌、策略隔离、审计日志、过期与越权两条失败路径，以及切回有效令牌的回退。

## 前置

- 原理版：`go 1.21+`（实测 macOS/arm64 Go 1.27.1；远程 Ubuntu 24.04.1 Go 1.24.5）。不联网、不取时间、不用随机数。
- 生产版：Linux 主机（实测 Ubuntu 24.04.1）、Vault 1.18.3、`curl`、`unzip`、`jq`。远程工作目录固定为 `/tmp/luban134-vault-20261214`。

## 原理版跑法

```bash
cd tools/examples/13.4-secrets
go run .
go build -o /tmp/key-rotation-demo-134 .
/tmp/key-rotation-demo-134
```

真实回显（本机与远程逐字一致，sha1 `be86d5895fb2c1259fd4c61a3841dcb34ca3dabd`）：

```text
缓存旧凭证的剩余 TTL 之和：55 秒
单密钥：旧 key 立即下线：55/200 次鉴权失败
双密钥：旧 key 保留 20 秒：0/200 次鉴权失败
```

远程复跑只需上传 `main.go` 与 `go.mod` 到 `/tmp/luban134-go-20261214/`，再执行 `go run .`。

## 生产版跑法（远程 Linux）

先下载并启动实验用的 Vault。注意 `-dev` 是内存存储的开发模式，仅用于复现机制；生产要换成 Integrated Storage、TLS 监听与 AppRole/OIDC 身份。

```bash
cd /tmp/luban134-vault-20261214
curl --noproxy '*' -fsSL -o vault_1.18.3_linux_amd64.zip \
  https://releases.hashicorp.com/vault/1.18.3/vault_1.18.3_linux_amd64.zip
unzip -o vault_1.18.3_linux_amd64.zip
./vault version
./vault server -dev -dev-root-token-id=luban134-root -dev-listen-address=127.0.0.1:18234
```

另开终端配置策略、审计与令牌：

```bash
cd /tmp/luban134-vault-20261214
export VAULT_ADDR=http://127.0.0.1:18234 VAULT_TOKEN=luban134-root
./vault audit enable file file_path=/tmp/luban134-vault-20261214/audit.log
./vault policy write app-read app-policy.hcl
./vault policy write other-only other-only-policy.hcl
./vault kv put -mount=secret app/config owner=orders db_password='S3cr!t-2026-12-14'
./vault token create -policy=app-read -ttl=5m -format=json > long.json
./vault token create -policy=app-read -ttl=2s -format=json > short.json
./vault token create -policy=other-only -ttl=5m -format=json > other.json
```

验证有效读取、审计与两条失败路径：

```bash
LONG=$(jq -r .auth.client_token long.json)
SHORT=$(jq -r .auth.client_token short.json)
OTHER=$(jq -r .auth.client_token other.json)
VAULT_TOKEN=$LONG ./vault kv get -mount=secret app/config; echo "exit=$?"
jq -r 'select(.request.path != null) | .request.path' audit.log | sort | uniq -c | sort -nr | head -6
sleep 4
VAULT_TOKEN=$SHORT ./vault kv get -mount=secret app/config; echo "exit=$?"   # 过期：403
VAULT_TOKEN=$OTHER ./vault kv get -mount=secret app/config; echo "exit=$?"   # 越权：403
VAULT_TOKEN=$LONG ./vault kv get -mount=secret app/config | sed -n '1,8p'; echo "exit=$?"
```

失败路径 1：`ttl=2s` 的令牌过期后返回 `Code: 403`，含 `invalid token` 与 `permission denied`，退出码 2。
失败路径 2：`other-only` 策略只覆盖 `secret/data/other/*`，读取 `app/config` 返回 `Code: 403`、`permission denied`，退出码 2。
回退：把 `VAULT_TOKEN` 切回 5 分钟有效令牌，同一个 `kv get` 恢复 `exit=0`；不需要删密钥或改策略。

## 浮动说明

- Vault 的 `created_time`、`utc_before` / `utc_after` 与集群 ID 随运行时间变化；文中只引用与结论相关的固定字段。
- 令牌值在回显里打码，完整值只存在远程 JSON 文件中；`long.json` / `short.json` / `other.json` 是本次实验生成的文件。
- 审计日志计数会随复跑次数增长；关键是 `secret/data/app/config` 这类请求路径能被查到。
- 原理版没有时间、随机数与网络依赖，两端输出逐字一致。
- 远程目录与实验数据保留原样；实验结束只停掉本次启动的 dev 进程，没有删除远程文件、目录或数据。

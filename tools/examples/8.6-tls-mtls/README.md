# 8.6 TLS 握手、证书与 mTLS — 可复现示例

对应节：[8.6 TLS 握手、证书与 mTLS](../../../v2/L0-运行时底座/8-网络/8.6-TLS握手、证书与mTLS.md)

两层演示都在这里：原理版是给定输入的手算账，生产版是真实 `crypto/tls` 服务端 + 客户端跑出的回显。本机 Go 1.27.1（macOS）与远程 Go 1.24.5（Ubuntu 24.04.1）逐字一致。

## 原理版：三笔账

```bash
cd principle && go run main.go
```

输出见 `principle/local-principle.txt` 与 `principle/remote-principle.txt`，sha1 均为 `c246f00a…`，逐字一致。三笔账：

- 握手 RTT：TLS 1.2 完整 = 2×150 = 300ms；TLS 1.3 完整 = 1×150 = 150ms；0-RTT = 首包即带数据。
- 证书链校验：完整链通过；只发叶证书、客户端无补链能力 → 失败；浏览器能 AIA 补链 → 通过；私有 CA 未装根 → 失败。
- 0-RTT 重放：一个首包被复制 1 次，写请求执行 2 次。

不联网、不取系统时间、不用随机数：给定输入输出固定。

## 生产版：真实 TLS 握手

证书由 `production/gencerts.go` 生成，日期与序列号写死（叶证书 2026-01-01 至 2027-01-01，过期证书 2020-01-01 至 2021-01-01），两端拿到逐字相同的 PEM。不要重新生成，否则日期漂移会让回显对不上。

```bash
cd production
bash run.sh          # 默认端口 19460；被占用可 PORT=19481 bash run.sh
```

真实环境：

- 本机：Go 1.27.1 darwin/arm64，输出 `production/local-production.txt`
- 远程：Go 1.24.5 linux/amd64，Ubuntu 24.04.1，输出 `production/remote-production.txt`

十个场景及其真实回显：

| 场景 | 服务端 | 客户端 | 关键回显 |
|---|---|---|---|
| 1 | fullchain，TLS 1.3 | 正常 | `握手成功 version=TLS1.3 peerCerts=2 校验通过=是` |
| 2 | fullchain，TLS 1.2 | 正常 | `握手成功 version=TLS1.2 peerCerts=2` |
| 3 | fullchain | 同进程连两次 | 第一次 `resumed=false`，第二次 `resumed=true` |
| 4 | 只发叶证书 | 正常 | `x509: certificate signed by unknown authority`，退出码 1 |
| 5 | 过期证书 | 正常 | `x509: certificate has expired` + 具体日期 |
| 6 | fullchain | SNI 错 | `certificate is valid for api.example.test, not wrong.example.test` |
| 7 | fullchain | `-nocertcheck` | `校验通过=否` 但仍 200：演示跳过校验的风险 |
| 8 | fullchain + `-mtls` | 不带客户端证书 | `remote error: tls: certificate required` |
| 9 | fullchain + `-mtls` | 带客户端证书 | 握手成功、200 |
| 10 | fullchain，去掉 `-mtls` | 正常 | 恢复 200：回滚演练 |

## 文件说明

- `principle/main.go` — 原理版三笔账
- `principle/local-principle.txt` / `remote-principle.txt` — 两端原样回显
- `production/gencerts.go` — 固定日期证书生成（仅在需要重建证书时运行）
- `production/server.go` / `client.go` / `resume.go` — 真实 TLS 服务端、客户端、会话复用演示
- `production/run.sh` — 十个场景一键跑，退出时只杀自己起的进程
- `production/local-production.txt` / `remote-production.txt` — 两端原样回显
- `production/*.pem` / `*.crt` / `*.key` — 固定日期的测试证书，可直接复用

## 浮动说明

- 场景 1/2/9/10 的 `Date` 响应头跟系统时钟走，两端不逐字一致；正文只引用 `version` / `peerCerts` / `校验通过` / 状态码这些稳定字段。
- 场景 5 的时间戳带本机时区（本机 `+08:00`、远程 `Z`），结论一致：当前时间晚于 2021-01-01。
- 会话票据是异步送达的，`resume.go` 里先读一次响应再等 200ms，确保第二次连接能复用。

# 47.5 南北向与东西向流量：示例区

对应节：[47.5 南北向与东西向流量](../../v2/L4-组件与技术/47-网关与入口/47.5-南北向与东西向流量.md)

这里有三件东西：两个把「放大倍数」和「握手成本」量出来的 Go 程序，一套能真跑的 Envoy 1.31 边缘 TLS 终结 + 内部 mTLS（含两条拒绝路径、一层重试、连接复用与降级），以及一份可直接复发的证书生成脚本（就在 `run.sh` 里）。

## 一、原理版

```
cd principle
go run ./retryamp
go run ./connreuse
```

本机输出（Go 1.27.1，macOS，2026-12-11）：

```
每层都重试 3 次：1 个用户请求 → 最下游被调用 64 次
只在入口重试 3 次：1 个用户请求 → 最下游被调用 4 次
每请求新建连接：200 次请求 → 200 次握手，耗时 172ms（每次 862µs）
4 条连接复用：  200 次请求 → 4 次握手，耗时 15ms（每次 74µs）
```

说明：

- `retryamp/main.go` 是纯调用链模拟，没有随机数，64 和 4 每次都一样。重试 3 次 = 4 次尝试（1 次原始 + 3 次重试），所以是 4³ 而不是 3³。
- `connreuse/main.go` 用本机 loopback 起一个自签证书的 TLS 服务端，Accept 返回即完成握手，所以「accept 次数 = 握手次数」。耗时数字随机器浮动（同一台机器重跑常见 141–172ms，复用组 14–15ms），倍数关系稳定在 10 倍上下。

## 二、生产版

前置：Docker 可用；镜像 `envoyproxy/envoy:v1.31-latest`（容器内 Envoy 1.31.10）、`alpine:3.20`；Go 1.21+；openssl。

```
bash run.sh          # 跑完自动清容器
KEEP=1 bash run.sh   # 保留容器，方便自己复核
```

脚本顺序：生成测试 CA 与四张证书 → 四份配置先 `--mode validate` → 起 backend / mesh / edge → A 正常链路 → B 无客户端证书 → C 野 CA 证书 → D 正例对照组 → E 一层重试放大 → F 连接复用 → G 摘掉 mTLS 降级。

本机实测输出（2026-12-11，macOS + Docker 29.9.2）：

```
### 四份配置 validate 通过

### A. 南北向入口：外部 HTTPS 进来，内部自动换成 mTLS
ok from backend
  -> 200
入口证书（对外）: subject=CN=edge-server X509v3 Subject Alternative Name: DNS:api.luban.local
入口到内部的客户端证书 SAN: URI:spiffe://luban/ns/default/sa/edge-gateway

### B. 失败路径 1：绕过入口直连内部网关，不带客户端证书
  curl: (56) LibreSSL SSL_read: LibreSSL/3.3.6: error:1404C45C:SSL routines:ST_OK:reason(1116), errno 0
  内部网关日志: 268435648:SSL routines:OPENSSL_internal:PEER_DID_NOT_RETURN_A_CERTIFICATE

### C. 失败路径 2：带「另一个集群」签的客户端证书（SAN 一模一样）
  curl: (56) LibreSSL SSL_read: LibreSSL/3.3.6: error:1404C418:SSL routines:ST_OK:tlsv1 alert unknown ca, errno 0
  内部网关日志: X509_verify_cert: certificate verification error at depth 0: unable to get local issuer certificate

### D. 正例对照：带本集群签发的客户端证书直连内部网关
ok from backend
  -> 200

### E. 重试放大：1 个用户请求，下游永远 503，内部网关配了 num_retries=3
  客户端看到: 503
  backend 实际收到请求数: 4
  内部网关重试次数（本次增量）: 3
  backend 日志里 /fail 命中（本次增量）: 4 次

### F. 连接复用：100 个客户端连接，上游只有几条
  客户端新建连接: 100
  100 次请求新增上游连接: 6
  100 次请求新增上游请求: 100

### G. 可退：临时摘掉内部 mTLS（edge-plain + mesh-plain），入口仍可用
ok from backend
  降级后: 200
  降级后直连内部网关（不带证书）: 200
```

浮动说明：

- F 的上游连接数每次跑会在 5–6 之间跳，取决于连接回收时机；「100 对个位数」这个关系不变。
- B / C 的 curl 报错文本来自 macOS 自带 curl 的 LibreSSL；换 OpenSSL / BoringSSL 的 curl，错误串不一样，但 Envoy 侧日志（`PEER_DID_NOT_RETURN_A_CERTIFICATE`、`unable to get local issuer certificate`）一致。
- 证书有效期 2 天，跑完留在 `certs/` 供复跑；过期就删掉整个目录，`run.sh` 会重新生成。

## 三、目录

```
backend/main.go       成功接口 /ok、永远 503 的 /fail、1.5 秒的 /slow
conf/edge.yaml        边缘入口：8443 终结 TLS，以客户端证书 mTLS 连内部
conf/mesh.yaml        内部网关：10000 要求客户端证书 + SAN 前缀校验，路由上配 num_retries=3
conf/edge-plain.yaml  降级用：入口到内部走明文
conf/mesh-plain.yaml  降级用：内部网关不校验客户端证书
principle/retryamp/   重试放大程序
principle/connreuse/  连接复用程序
run.sh                证书生成 + 起服务 + 七幕实测 + 收尾
```

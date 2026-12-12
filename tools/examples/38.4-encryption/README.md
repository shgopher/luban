# 38.4 加密：可运行示例

对应章节：[38.4 加密：对称、非对称、AEAD、密钥管理](../../v2/L3-质量属性/38-安全/38.4-加密.md)。

本目录分两层，互不依赖，都能独立跑：

- `principle/`：原理版。同一份 128 字节明文走 ECB 与 GCM，统计重复块、篡改反应、nonce 重用的异或关系，再用 P-256 做一次签名/验签。
- `production/`：生产版。信封加密与 KEK 轮换、口令 KDF、本机 HTTPS 握手及两条失败路径。密钥、证书都是演示物。

环境：macOS Apple M1、Go 1.27.1、OpenSSL 4.0.3；命令统一用 `GO111MODULE=off`，不拉外部模块。

## 跑法

```bash
cd tools/examples/38.4-encryption

# 原理版
GO111MODULE=off go run ./principle

# 生产版：先生成演示证书（1 天有效），再编译
cd production && sh gen-certs.sh && GO111MODULE=off go build -o /tmp/luban384demo .

/tmp/luban384demo -mode envelope -size 1024      # 1 KB/条，100 条
/tmp/luban384demo -mode envelope -size 102400    # 100 KB/条，100 条
/tmp/luban384demo -mode kdf                       # PBKDF2 600000 次 vs 裸 SHA-256
/tmp/luban384demo -mode tls                       # 本机 127.0.0.1:18443
/tmp/luban384demo -mode wrong-kek                 # 失败路径：用错 KEK
```

`gen-certs.sh` 用 OpenSSL 建一张自建 CA，再签发 `CN=localhost` 的服务器证书；SAN 只写 `DNS:localhost`，便于稳定复现「域名不对」的失败。

## 真实回显

原始输出在 `raw/`：

- `raw/38.4-principle-2026-12-13.txt`：ECB 7/8 重复、GCM 0/8、nonce 重用的异或值、P-256 签名结果。
- `raw/38.4-production-2026-12-13.txt`：两档信封加密轮换耗时、KDF 耗时、三种 TLS 客户端结果。
- `raw/38.4-failures-2026-12-13.txt`：错 KEK 的 `cipher: message authentication failed`，程序退出码 2。
- `raw/38.4-certs-2026-12-13.txt`：证书生成回显。

几个关键数（本机实测，时间会漂）：

| 观测 | 1 KB/条 | 100 KB/条 |
|---|---|---|
| 重包 100 个 DEK | 201.791µs | 166.375µs |
| 全量重加密 100 条数据 | 367.208µs | 8.915083ms |
| 倍数（全量/包裹） | 1.8 | 53.6 |

KDF：PBKDF2 60 万次 69.187541ms；裸 SHA-256 同样次数 31.310542ms；折算单次尝试约 69ms 对 52ns。TLS：正确 CA+域名拿到 HTTP 200 / TLS 1.3 / `TLS_AES_128_GCM_SHA256`；不装 CA 报 `x509: “localhost” certificate is not trusted`；域名不匹配报 `certificate is valid for localhost, not wrong.example.com`。

## 浮动说明

- GCM 的 nonce 与密文字节每次不同；正文只引用「重复块数」「是否相同」「是否报错」这类稳定结论。
- P-256 的 ASN.1 签名长度会随随机签名值浮动（本次 71 字节）。
- 所有耗时受机器负载影响；要看的是「重包处理 6000 字节不随数据大小变，全量重加密随数据量涨」这个趋势，不是具体微秒。
- `production/certs/` 里的私钥与程序里的 KEK 都是演示值，不要用于任何真实系统。
- 本次实验全部在本机完成，没有创建、修改或删除远程对象。

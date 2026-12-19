# 42.7 gRPC mTLS 与服务身份示例

对应 [42.7 gRPC mTLS 与服务身份](../../../v2/L4-组件与技术/42-远程调用/42.7-gRPC-mTLS与服务身份.md)。

- `gen_certs.sh`：用 OpenSSL 生成本地测试 CA、server（SAN localhost/127.0.0.1）、order-service（SAN `URI:spiffe://shop.example.com/service/order`）、intern（无 URI）和不受信 rogue-ca 签发的伪造 order 证书。
- `main.go`：gRPC 服务端（`RequireAndVerifyClientCert` + `ClientCAs` + 拦截器按 SPIFFE URI 授权）和客户端（RootCAs + ServerName + 客户端证书），用 `grpc_health_v1.Health/Check` 验证链路。
- `run.sh` → `raw.txt`：真实输出六种场景：合法证书 OK、无客户端证书拒绝、ServerName 不匹配失败、CA 不受信失败、rogue 证书拒绝、合法 CA 的 intern 证书被 PermissionDenied；末尾为 server 端身份日志。
- 依赖 Go 1.27.1、`google.golang.org/grpc v1.76.0`（`go.mod`/`go.sum` 已锁定）。

边界：静态自签证书；未部署 SPIRE/Istio/cert-manager，未验证自动轮换与真实服务网格。

#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:$PATH
cd "$(dirname "$0")"
go build -o /tmp/grpc_mtls .
/tmp/grpc_mtls -mode=server > /tmp/grpc_server.log 2>&1 &
SPID=$!
trap 'kill $SPID 2>/dev/null || true' EXIT
sleep 1
C() { /tmp/grpc_mtls -mode=client -addr 127.0.0.1:50051 "$@"; }
echo "=== gRPC mTLS 实测（grpc-go v1.76.0，server RequireAndVerifyClientCert） ==="
echo "--- 1) 合法客户端证书（CN=order-service, URI=spiffe://shop.example.com/service/order）+ 正确 CA/ServerName ---"
C -ca certs/ca.crt -cert certs/order.crt -key certs/order.key -server-name localhost
echo "--- 2) 不带客户端证书 ---"
C -ca certs/ca.crt -server-name localhost
echo "--- 3) 合法证书但 ServerName 不匹配（wrong.example.com） ---"
C -ca certs/ca.crt -cert certs/order.crt -key certs/order.key -server-name wrong.example.com
echo "--- 4) 不传 CA（用系统信任库，自签 CA 不受信） ---"
C -ca "" -cert certs/order.crt -key certs/order.key -server-name localhost
echo "--- 5) 伪造的客户端证书（同 CN/同 SPIFFE URI，但由 rogue-ca 签发） ---"
C -ca certs/ca.crt -cert certs/rogue.crt -key certs/rogue.key -server-name localhost
echo "--- 6) 合法 CA 签发的 intern 证书（认证通过、但应用授权拦截） ---"
C -ca certs/ca.crt -cert certs/intern.crt -key certs/intern.key -server-name localhost
sleep 0.3
echo
echo "=== server 端看到的对端身份与授权日志 ==="
cat /tmp/grpc_server.log

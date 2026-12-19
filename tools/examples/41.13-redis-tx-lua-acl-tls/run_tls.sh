#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
T() { docker exec redis41-tls redis-cli "$@"; }
echo "=== Redis TLS：server 强制 TLS 且要求客户端证书（--tls-auth-clients yes） ==="
docker exec redis41-tls redis-cli --version
echo "--- 1) 明文连 TLS 端口（预期失败） ---"
T -p 6380 PING 2>&1 || true
echo "--- 2) TLS 但不带客户端证书（预期握手失败/断连） ---"
docker exec redis41-tls redis-cli --tls --cacert /tls/ca.crt -h localhost -p 6380 PING 2>&1 || true
echo "--- 3) TLS 但不验证服务端证书（自签 CA 不在信任链，预期失败） ---"
docker exec redis41-tls redis-cli --tls -h localhost -p 6380 PING 2>&1 || true
echo "--- 4) 正确 cacert + 客户端证书 + 私钥（预期 PONG） ---"
docker exec redis41-tls redis-cli --tls --cacert /tls/ca.crt --cert /tls/client.crt --key /tls/client.key -h localhost -p 6380 PING
echo "--- 5) TLS 会话里执行命令 ---"
docker exec redis41-tls redis-cli --tls --cacert /tls/ca.crt --cert /tls/client.crt --key /tls/client.key -h localhost -p 6380 SET tls:k ok
docker exec redis41-tls redis-cli --tls --cacert /tls/ca.crt --cert /tls/client.crt --key /tls/client.key -h localhost -p 6380 GET tls:k
echo "--- 6) 证书主题/有效期检查 ---"
openssl x509 -in tls/redis.crt -noout -subject -issuer -dates -ext subjectAltName

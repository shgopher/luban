#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
cd "$(dirname "$0")"
mkdir -p tls
if [ ! -f tls/client.crt ]; then
  (cd tls
   openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.crt -days 30 -subj "/CN=luban-redis-ca" >/dev/null 2>&1
   openssl req -newkey rsa:2048 -nodes -keyout redis.key -out redis.csr -subj "/CN=localhost" >/dev/null 2>&1
   printf 'subjectAltName=DNS:localhost,IP:127.0.0.1\n' > ext.cnf
   openssl x509 -req -in redis.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out redis.crt -days 30 -extfile ext.cnf >/dev/null 2>&1
   openssl req -newkey rsa:2048 -nodes -keyout client.key -out client.csr -subj "/CN=app-client" >/dev/null 2>&1
   openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out client.crt -days 30 >/dev/null 2>&1)
fi
docker rm -f redis41 redis41-tls >/dev/null 2>&1 || true
docker run -d --name redis41 -p 16379:6379 redis:7.4.2-alpine redis-server --save '' --appendonly no >/dev/null
docker run -d --name redis41-tls -p 16380:6380 -v "$(pwd)/tls:/tls:ro" redis:7.4.2-alpine redis-server --port 0 --tls-port 6380 --tls-cert-file /tls/redis.crt --tls-key-file /tls/redis.key --tls-ca-cert-file /tls/ca.crt --tls-auth-clients yes >/dev/null
sleep 1

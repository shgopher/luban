#!/bin/sh
# 只在本地生成演示用的 CA 与服务器证书；不要把这些私钥用于真实系统。
set -eu
cd "$(dirname "$0")"
mkdir -p certs

openssl req -x509 -newkey rsa:2048 -nodes -keyout certs/ca.key -out certs/ca.crt \
  -days 1 -subj "/CN=luban 38.4 demo CA" \
  -addext "basicConstraints=critical,CA:TRUE"

openssl req -new -newkey rsa:2048 -nodes -keyout certs/server.key -out certs/server.csr \
  -config server.cnf

openssl x509 -req -in certs/server.csr -CA certs/ca.crt -CAkey certs/ca.key \
  -CAcreateserial -out certs/server.crt -days 1 \
  -extfile server.cnf -extensions v3

echo "已生成 certs/ca.crt、certs/server.crt、certs/server.key（演示用，私钥不要外传）"

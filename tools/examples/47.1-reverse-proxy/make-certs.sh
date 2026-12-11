#!/usr/bin/env bash
# 生成自签证书：CN 与 SAN 都是 api.example.com，1 年有效期
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p nginx/certs
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -keyout nginx/certs/privkey.pem \
  -out nginx/certs/fullchain.pem \
  -subj "/CN=api.example.com" \
  -addext "subjectAltName=DNS:api.example.com" 2>/dev/null
openssl x509 -in nginx/certs/fullchain.pem -noout -subject -dates
echo "证书已生成：nginx/certs/fullchain.pem（curl 用 --cacert 校验，不用 -k）"

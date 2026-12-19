#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p certs && cd certs
openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.crt -days 30 -subj "/CN=luban-grpc-ca" >/dev/null 2>&1
openssl req -newkey rsa:2048 -nodes -keyout server.key -out server.csr -subj "/CN=localhost" >/dev/null 2>&1
printf 'subjectAltName=DNS:localhost,IP:127.0.0.1\n' > server.ext
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out server.crt -days 30 -extfile server.ext >/dev/null 2>&1
openssl req -newkey rsa:2048 -nodes -keyout order.key -out order.csr -subj "/CN=order-service" >/dev/null 2>&1
printf 'subjectAltName=URI:spiffe://shop.example.com/service/order\n' > order.ext
openssl x509 -req -in order.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out order.crt -days 30 -extfile order.ext >/dev/null 2>&1
openssl req -newkey rsa:2048 -nodes -keyout intern.key -out intern.csr -subj "/CN=intern" >/dev/null 2>&1
openssl x509 -req -in intern.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out intern.crt -days 30 >/dev/null 2>&1
openssl req -x509 -newkey rsa:2048 -nodes -keyout rogue-ca.key -out rogue-ca.crt -days 30 -subj "/CN=rogue-ca" >/dev/null 2>&1
openssl req -newkey rsa:2048 -nodes -keyout rogue.key -out rogue.csr -subj "/CN=order-service" >/dev/null 2>&1
printf 'subjectAltName=URI:spiffe://shop.example.com/service/order\n' > rogue.ext
openssl x509 -req -in rogue.csr -CA rogue-ca.crt -CAkey rogue-ca.key -CAcreateserial -out rogue.crt -days 30 -extfile rogue.ext >/dev/null 2>&1

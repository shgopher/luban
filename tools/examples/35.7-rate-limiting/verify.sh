#!/bin/sh
# 35.7 限流：一条命令复跑算法输出与 Nginx 四条生产路径
# 前置：Go 1.20+、Docker（生产部分）；curl（已加 --noproxy '*' 绕过本机代理）
set -e
cd "$(dirname "$0")"

echo '=== Go 算法对比 ==='
go run main.go

echo '=== nginx -t ==='
docker run --rm --entrypoint nginx -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine -t

echo '=== 12 curl ==='
docker rm -f nginx-limit >/dev/null 2>&1 || true
docker run --rm -d --name nginx-limit -p 18080:8080 \
  -v "$PWD/nginx.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine >/dev/null
sleep 1
for i in $(seq 1 12); do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code} ' http://127.0.0.1:18080/
done; echo

echo '=== dry-run：只记录不拒绝 ==='
cp nginx.conf /tmp/357-nginx.conf.bak
cp nginx-dry.conf nginx.conf
docker exec nginx-limit nginx -t && docker exec nginx-limit nginx -s reload
sleep 1
for i in $(seq 1 12); do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code} ' http://127.0.0.1:18080/
done; echo
docker logs nginx-limit 2>&1 | grep 'dry run' | tail -1 || true
cp /tmp/357-nginx.conf.bak nginx.conf
docker exec nginx-limit nginx -t && docker exec nginx-limit nginx -s reload >/dev/null
docker rm -f nginx-limit >/dev/null

echo '=== 坏配置 ==='
docker run --rm --entrypoint nginx -v "$PWD/bad.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine -t || true

echo '=== key 选错：X-Forwarded-For ==='
docker rm -f nginx-limit-xff >/dev/null 2>&1 || true
docker run --rm -d --name nginx-limit-xff -p 18081:8080 \
  -v "$PWD/nginx-xff.conf:/etc/nginx/nginx.conf:ro" nginx:1.27-alpine >/dev/null
sleep 1
echo 'distinct:'
for i in $(seq 1 12); do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code} ' -H "X-Forwarded-For: 10.0.0.$i" http://127.0.0.1:18081/
done; echo
echo 'same:'
for i in $(seq 1 12); do
  curl --noproxy '*' -s -o /dev/null -w '%{http_code} ' -H "X-Forwarded-For: 203.0.113.9" http://127.0.0.1:18081/
done; echo
docker rm -f nginx-limit-xff >/dev/null

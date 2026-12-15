#!/usr/bin/env bash
set -u

echo '=== reload current config ==='
docker exec lb89-front nginx -s reload 2>&1 || true

echo '=== nginx -t ==='
docker exec lb89-front nginx -t 2>&1

echo '=== L4: four requests carrying the same path ==='
for i in 1 2 3 4; do
  curl -sS "http://127.0.0.1:41080/api/ping"
done

echo '=== L7: one keep-alive connection, two different paths ==='
curl -sS --http1.1 -H 'Connection: keep-alive' \
  http://127.0.0.1:41081/api/ping \
  http://127.0.0.1:41081/admin/ping

echo '=== L7: verbose output proving connection reuse ==='
curl -v --http1.1 -H 'Connection: keep-alive' \
  http://127.0.0.1:41081/api/ping \
  http://127.0.0.1:41081/admin/ping 2>&1

echo '=== failure path: stop backend A ==='
docker stop lb89-backend-a >/dev/null
echo 'first /api request:'
curl -sS -o /dev/null -w 'HTTP %{http_code}\n' http://127.0.0.1:41081/api/ping || true
echo 'second /api request:'
curl -sS http://127.0.0.1:41081/api/ping || true
echo 'L4 request after A stopped:'
curl -sS http://127.0.0.1:41080/api/ping || true

echo '=== failure evidence from nginx log ==='
docker logs lb89-front 2>&1 | tail -12

echo '=== recover backend A ==='
docker start lb89-backend-a >/dev/null
sleep 1
curl -sS http://127.0.0.1:41081/api/ping

echo '=== rollback drill: restore host config and reload ==='
cp /tmp/luban-8.9-l4-l7/nginx-front.conf /tmp/luban-8.9-l4-l7/nginx-front.conf.bak
cp /tmp/luban-8.9-l4-l7/nginx-front.conf.bak /tmp/luban-8.9-l4-l7/nginx-front.conf
docker exec lb89-front nginx -s reload 2>&1
echo 'reload ok'

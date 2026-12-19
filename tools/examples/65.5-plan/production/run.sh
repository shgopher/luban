#!/bin/sh
# 在远程 Ubuntu 上用真实 nginx 1.26 验证租户级灰度路由、放量、失败与回滚。
set -u
D=/root/luban655/65.5-plan/production
NET=luban655-net
cleanup() {
  docker rm -f 655-v1 655-v2 655-edge >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT

cd "$D" || exit 1
cleanup
docker network create "$NET" >/dev/null
docker run -d --rm --name 655-v1 --network "$NET" \
  -v "$D/v1.conf:/etc/nginx/nginx.conf:ro" nginx:1.26-alpine >/dev/null
docker run -d --rm --name 655-v2 --network "$NET" \
  -v "$D/v2.conf:/etc/nginx/nginx.conf:ro" nginx:1.26-alpine >/dev/null
docker run -d --rm --name 655-edge --network "$NET" -p 18865:8080 \
  -v "$D/edge.conf:/etc/nginx/nginx.conf:ro" \
  -v "$D/tenant-map.conf:/etc/nginx/tenant-map.conf:ro" nginx:1.26-alpine >/dev/null

for i in 1 2 3 4 5; do
  curl -sf http://127.0.0.1:18865/ping >/dev/null 2>&1 && break
  sleep 0.5
done

echo "== 0. 环境与版本 =="
docker exec 655-edge nginx -v 2>&1
docker exec 655-edge nginx -t 2>&1

echo "== 1. B0 路由：只有 tenant-acme 在 v2，其余默认 v1 =="
echo "-- 初始映射 --"
cat tenant-map.conf
for t in tenant-acme tenant-beta tenant-cobalt; do
  printf "%s -> " "$t"
  curl -sS -H "X-Tenant-Id: $t" http://127.0.0.1:18865/orders/42
done
printf "无租户头 -> "
curl -sS http://127.0.0.1:18865/orders/42
printf "未知租户 -> "
curl -sS -H "X-Tenant-Id: tenant-zzz" http://127.0.0.1:18865/orders/42

echo "== 2. 同一租户的两个用户必须走同一版本 =="
printf "tenant-acme/alice -> "
curl -sS -H "X-Tenant-Id: tenant-acme" -H "X-User-Id: alice" http://127.0.0.1:18865/orders/42
printf "tenant-acme/bob   -> "
curl -sS -H "X-Tenant-Id: tenant-acme" -H "X-User-Id: bob" http://127.0.0.1:18865/orders/42

echo "== 3. B1 放量：把 tenant-beta 加入 v2，nginx -t 后 reload =="
cat > tenant-map.conf <<'EOF'
# 租户 -> 后端映射：改这个文件并 nginx -s reload 就是放量 / 回滚
map $http_x_tenant_id $backend {
    default       v1;
    "tenant-acme" v2;   # B0：内部租户 dogfood
    "tenant-beta" v2;   # B1：友好客户
}
EOF
docker exec 655-edge nginx -t 2>&1
docker exec 655-edge nginx -s reload 2>&1
sleep 0.5
printf "tenant-beta -> "
curl -sS -H "X-Tenant-Id: tenant-beta" http://127.0.0.1:18865/orders/42
printf "tenant-cobalt -> "
curl -sS -H "X-Tenant-Id: tenant-cobalt" http://127.0.0.1:18865/orders/42

echo "== 4. 失败路径一：v2 实例卡死（docker pause），v2 租户拿到 504，v1 租户不受影响 =="
docker pause 655-v2 >/dev/null
printf "tenant-acme(HTTP / body 首行) -> "
curl -sS -o /tmp/655-body -w "HTTP %{http_code} " -H "X-Tenant-Id: tenant-acme" http://127.0.0.1:18865/orders/42
sed -n '4p' /tmp/655-body
printf "tenant-cobalt -> "
curl -sS -H "X-Tenant-Id: tenant-cobalt" http://127.0.0.1:18865/orders/42
echo "-- edge 错误日志（最后 1 行）--"
docker logs 655-edge 2>&1 | grep -E "upstream|timed out" | tail -1

echo "== 5. 回滚：把所有租户切回 v1，nginx -t 后 reload，恢复 =="
cat > tenant-map.conf <<'EOF'
# 回滚：所有租户都走 v1
map $http_x_tenant_id $backend {
    default v1;
}
EOF
docker exec 655-edge nginx -t 2>&1
docker exec 655-edge nginx -s reload 2>&1
sleep 0.5
printf "tenant-acme -> "
curl -sS -H "X-Tenant-Id: tenant-acme" http://127.0.0.1:18865/orders/42
printf "tenant-beta -> "
curl -sS -H "X-Tenant-Id: tenant-beta" http://127.0.0.1:18865/orders/42
docker unpause 655-v2 >/dev/null

echo "== 6. 失败路径二：映射文件写错，nginx -t 拦下，旧配置继续服务 =="
cp tenant-map.conf tenant-map.good
cat > tenant-map.conf <<'EOF'
map $http_x_tenant_id $backend {
    default v1
    "tenant-acme" v2;
}
EOF
docker exec 655-edge nginx -t 2>&1 || true
docker exec 655-edge nginx -s reload 2>&1 || true
sleep 0.5
printf "tenant-acme（坏配置下仍按旧配置返回） -> "
curl -sS -H "X-Tenant-Id: tenant-acme" http://127.0.0.1:18865/orders/42
cp tenant-map.good tenant-map.conf
docker exec 655-edge nginx -t 2>&1

echo "== 7. 额外坑：后端容器被删后，nginx -t 报 host not found =="
docker rm -f 655-v2 >/dev/null
docker exec 655-edge nginx -t 2>&1 || true
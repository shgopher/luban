#!/bin/bash
# 41.7 生产版 L3 演示：Nginx proxy_cache 作为最外层缓存。
# 演示三件事：
#   ① 读路径 MISS -> HIT（L3 命中时连应用进程都不经过）
#   ② 失败路径：写新值后只删了 L2，L3 没人失效 —— 旧值在 Nginx 里活到 TTL
#   ③ TTL 兜底：10 秒后缓存过期，自动回源拿到新值
set -e
cd "$(dirname "$0")"

redis-server --port 6394 --daemonize yes --save '' --appendonly no 2>/dev/null || true
redis-cli -p 6394 flushall >/dev/null

./prod -scenario=serve 2>serve.log &
APP_PID=$!
trap 'kill $APP_PID 2>/dev/null; docker rm -f nginx41 2>/dev/null' EXIT
sleep 1

docker rm -f nginx41 2>/dev/null || true
docker run --rm -d --name nginx41 -p 8091:8080 \
  --add-host=host.docker.internal:host-gateway \
  -v "$PWD/../nginx":/etc/nginx:ro nginx:1.27-alpine >/dev/null
sleep 1

echo "== ① 冷启动：第一次 MISS（回源到应用），第二次 HIT（L3 命中，不碰应用）=="
echo '$ curl -D - http://localhost:8091/price'
curl --noproxy '*' -s -D - http://localhost:8091/price
echo
echo '$ 再请求一次（看 X-Cache-Status）'
curl --noproxy '*' -s -D - http://localhost:8091/price | grep -E "HTTP/|X-Cache-Status|price"
echo
echo "== ② 失败路径：写新值（DB=9900，删 L2），但 L3 没人失效 =="
echo '$ curl -X POST http://localhost:8090/write'
curl --noproxy '*' -s -X POST http://localhost:8090/write
echo
echo '-- 直接问应用：L2 已删，回源 DB 拿到新值 --'
curl --noproxy '*' -s -D - http://localhost:8090/price | grep -E "X-Hit-Layer|price"
echo
echo '-- 但经过 Nginx 的用户仍然拿到旧值 8900（HIT，源站再新也传不出去）--'
curl --noproxy '*' -s -D - http://localhost:8091/price | grep -E "X-Cache-Status|price"
echo
echo "== ③ TTL 兜底：proxy_cache_valid 10s 过期后，自动回源拿到新值 =="
sleep 11
curl --noproxy '*' -s -D - http://localhost:8091/price | grep -E "X-Cache-Status|price"
echo
echo "== 附：Redis 里 key 的 TTL 与命中计数（应用读路径给 L2 写了 5min TTL）=="
redis-cli -p 6394 SET demo:probe x EX 287 >/dev/null
echo '$ redis-cli -p 6394 TTL demo:probe'
redis-cli -p 6394 TTL demo:probe
echo '$ redis-cli -p 6394 INFO stats | grep -E "keyspace_hits|keyspace_misses"'
redis-cli -p 6394 INFO stats | grep -E 'keyspace_hits|keyspace_misses'
echo
echo "== 应用进程的逐请求日志（hit= 命中层，dbLoads= 累计回源次数）=="
cat serve.log

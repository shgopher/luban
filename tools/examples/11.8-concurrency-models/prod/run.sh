#!/bin/bash
# 11.8 生产版总脚本（远程 Ubuntu 24.04.1 上执行）。
# 只创建 /root/luban118-probe 目录下的文件与 luban118-* 容器；不删除任何既有内容。
set -u
D=/root/luban118-probe
mkdir -p "$D"
echo "=== env ==="
grep -E "^(NAME|VERSION_ID)=" /etc/os-release | tr "\n" " "; echo
uname -r
nproc
go version
gcc --version | head -1
docker version --format 'docker={{.Server.Version}}'

echo "=== 1) 真机创建/注册成本 ==="
cd "$D"
CGO_ENABLED=1 go build -o costs costs.go && ./costs

echo "=== 2) Redis 7.4.1 单 Reactor 阻塞与连接上限 ==="
docker run -d --name luban118-redis -p 36379:6379 \
  redis:7.4.1 redis-server --save '' --appendonly no >/dev/null 2>&1 || true
for i in 1 2 3 4 5 6 7 8 9 10; do
  if docker exec luban118-redis redis-cli PING 2>/dev/null | grep -q PONG; then break; fi
  sleep 0.3
done
docker exec luban118-redis redis-cli INFO server | grep -E '^redis_version|^os:'
go build -o redislat redislat.go && ./redislat 127.0.0.1:36379

echo "=== 3) Nginx 1.27-alpine 多 Reactor 配置与坏配置 ==="
docker run -d --name luban118-nginx -p 38081:80 nginx:1.27-alpine >/dev/null 2>&1 || true
sleep 1
docker exec luban118-nginx nginx -v 2>&1
echo "--- good config ---"
docker exec luban118-nginx nginx -t 2>&1
echo "--- bad config ---"
docker exec luban118-nginx sh -c "printf 'events { worker_connections 0; }\n' > /etc/nginx/bad.conf && nginx -t -c /etc/nginx/bad.conf" 2>&1 || true
echo "--- rollback to good config ---"
docker exec luban118-nginx nginx -t 2>&1
echo "--- master and workers ---"
docker exec luban118-nginx sh -c "ps -o pid,ppid,comm -C nginx 2>/dev/null || ps aux | grep '[n]ginx'" 2>&1
echo "--- host sockets ---"
ss -s | head -3

echo "=== done; 未删除任何容器、镜像、目录或文件 ==="

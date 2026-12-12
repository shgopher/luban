#!/usr/bin/env bash
# 47.0 一键复现：原理版（30 行 Go） + 生产版（nginx:1.28-alpine）
# 用法（远程 Ubuntu 24.04 / root）：bash /root/n470/run.sh
#     bash /root/n470/run.sh down        只清理
# 完整真实回显见同目录 raw.txt。
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
BASE=/root/n470
IMG=nginx:1.28-alpine

ccurl() { curl --noproxy '*' -sS "$@"; }

reset() {
  [[ -f "$BASE/principle.pid" ]] && kill "$(cat "$BASE/principle.pid")" 2>/dev/null || true
  rm -f "$BASE/principle.pid"
  docker rm -f n470 n470-backend-a n470-backend-b >/dev/null 2>&1 || true
  docker network rm n470net >/dev/null 2>&1 || true
}

if [[ "${1:-}" == "down" ]]; then
  echo "===== 退：清理全部实验资源 ====="
  reset
  echo "--- 验证：容器列表里还有没有 n470 ---"
  docker ps -a --format '{{.Names}} {{.Status}}' | grep -i n470 || echo NO_N470_CONTAINER
  echo CLEAN_DONE
  exit 0
fi

reset
mkdir -p "$BASE/conf" "$BASE/www"

echo "===== 0 环境 ====="
. /etc/os-release && echo "$PRETTY_NAME"
uname -m
docker --version

echo "===== 1 装：拉钉死版本的镜像 ====="
docker pull "$IMG" 2>&1 | tail -3
docker run --rm "$IMG" cat /etc/nginx/mime.types > "$BASE/conf/mime.types"
sed -i 's/它换内容了/它活了/' "$BASE/www/index.html"
[[ -x "$BASE/backend-linux-amd64" ]] || cp "$HERE/backend-linux-amd64" "$BASE/backend-linux-amd64"
[[ -x "$BASE/principle-linux-amd64" ]] || cp "$HERE/principle-linux-amd64" "$BASE/principle-linux-amd64"

echo "===== 2 原理版：30 行 Go 最小 nginx ====="
docker network create n470net
docker run -d --name n470-backend-a --network n470net \
  -p 127.0.0.1:9001:9001 \
  -e BACKEND_NAME=backend-a -e BACKEND_PORT=9001 \
  -v "$BASE/backend-linux-amd64:/app:ro" alpine:3.20 /app
docker run -d --name n470-backend-b --network n470net \
  -p 127.0.0.1:9002:9002 \
  -e BACKEND_NAME=backend-b -e BACKEND_PORT=9002 \
  -v "$BASE/backend-linux-amd64:/app:ro" alpine:3.20 /app
sleep 1
cd "$BASE"
./principle-linux-amd64 > "$BASE/principle.log" 2>&1 &
echo $! > "$BASE/principle.pid"
sleep 1
echo "--- 静态请求 ---"
ccurl http://127.0.0.1:8080/ | grep h1
echo "--- /api/ 代理请求 ---"
ccurl http://127.0.0.1:8080/api/echo
echo "--- 停掉唯一上游 ---"
docker stop n470-backend-a
echo "--- 再打 /api/ ---"
ccurl -i http://127.0.0.1:8080/api/echo | head -1
echo "--- 恢复上游、关掉最小 nginx ---"
docker start n470-backend-a >/dev/null
sleep 1
kill "$(cat "$BASE/principle.pid")" 2>/dev/null || true
rm -f "$BASE/principle.pid"

echo "===== 3 起：静态站点的 nginx ====="
cp "$HERE/conf/nginx.conf.v1" "$BASE/conf/nginx.conf"
docker run -d --name n470 --network n470net -p 80:80 \
  -v "$BASE/conf:/etc/nginx:ro" \
  -v "$BASE/www:/var/www/site:ro" "$IMG"
sleep 1
echo "--- 版本 ---"
docker exec n470 nginx -v
echo "--- 配置试运行 ---"
docker exec n470 nginx -t

echo "===== 4 静态站点：回文件 ====="
echo "--- curl -i / 头 8 行 ---"
ccurl -i http://127.0.0.1/ | head -8
echo "--- 404 ---"
ccurl -i http://127.0.0.1/missing.html | head -1
echo "--- access log 中那条 404 ---"
docker logs n470 2>&1 | grep -F '"GET /missing.html' | tail -1
echo "--- error log 中那条 404 的原因 ---"
docker logs n470 2>&1 | grep -F 'open()' | tail -1

echo "===== 5 反向代理：单上游 ====="
cp "$HERE/conf/nginx.conf.v2" "$BASE/conf/nginx.conf"
docker exec n470 nginx -t
docker exec n470 nginx -s reload
sleep 1
echo "--- curl /api/echo ---"
ccurl http://127.0.0.1/api/echo
echo "--- 静态仍然可用 ---"
ccurl http://127.0.0.1/ | grep h1

echo "===== 6 upstream：两台上游轮询 ====="
cp "$HERE/conf/nginx.conf.v3" "$BASE/conf/nginx.conf"
docker exec n470 nginx -t
docker exec n470 nginx -s reload
sleep 1
echo "--- 连续四次 ---"
for i in 1 2 3 4; do ccurl http://127.0.0.1/api/echo; done

echo "===== 7 失败路径 A：挂掉一台，用户无感 ====="
docker stop n470-backend-a >/dev/null
sleep 1
echo "--- 连续三次 ---"
for i in 1 2 3; do ccurl http://127.0.0.1/api/echo; done
echo "--- error log ---"
docker logs n470 2>&1 | grep -F 'connect() failed' | tail -1

echo "===== 8 失败路径 B：两台全挂，502 ====="
docker stop n470-backend-b >/dev/null
sleep 1
ccurl -i http://127.0.0.1/api/echo | head -2
echo "--- access log 中的 502 ---"
docker logs n470 2>&1 | grep -E '" 502 ' | tail -1
echo "--- error log 最后两条 ---"
docker logs n470 2>&1 | grep -F 'connect() failed' | tail -2
echo "--- 恢复两台并 reload ---"
docker start n470-backend-a n470-backend-b >/dev/null
sleep 1
docker exec n470 nginx -s reload
sleep 1

echo "===== 9 失败路径 C：名单里有端口没人监听 ====="
cp "$HERE/conf/nginx.conf.dead" "$BASE/conf/nginx.conf"
docker exec n470 nginx -t
docker exec n470 nginx -s reload
sleep 1
echo "--- 用户侧 ---"
ccurl http://127.0.0.1/api/echo
echo "--- error log 指向 9999 ---"
docker logs n470 2>&1 | grep -F '127.0.0.1:9999' | tail -1
cp "$HERE/conf/nginx.conf.v3" "$BASE/conf/nginx.conf"
docker exec n470 nginx -s reload
sleep 1

echo "===== 10 reload：worker 换血，master 不动 ====="
echo "--- reload 前 ---"
docker top n470 | grep nginx
docker exec n470 nginx -s reload
sleep 1
echo "--- reload 后 ---"
docker top n470 | grep nginx

echo "===== 11 失败路径 D：坏配置被拒，老配置继续服务 ====="
cp "$HERE/conf/nginx.conf.v3" "$BASE/conf/nginx.conf"
sed -i 's#proxy_pass http://backend;#proxy_pass http://backend#' "$BASE/conf/nginx.conf"
echo "--- nginx -t ---"
docker exec n470 nginx -t
echo "--- nginx -s reload ---"
docker exec n470 nginx -s reload
echo "--- 用户侧仍旧 200 ---"
ccurl -i http://127.0.0.1/ | head -1
cp "$HERE/conf/nginx.conf.v3" "$BASE/conf/nginx.conf"
docker exec n470 nginx -t
docker exec n470 nginx -s reload
sleep 1

echo "===== 12 改静态文件不需要 reload ====="
sed -i 's/它活了/它换内容了/' "$BASE/www/index.html"
ccurl http://127.0.0.1/ | grep h1

echo "===== 13 退：优雅退出并清理 ====="
docker exec n470 nginx -s quit
sleep 1
docker rm -f n470 n470-backend-a n470-backend-b
docker network rm n470net
echo "--- 验证 ---"
docker ps -a --format '{{.Names}} {{.Status}}' | grep -i n470 || echo NO_N470_CONTAINER
echo CLEAN_DONE

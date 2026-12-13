#!/bin/bash
# 远程 Linux 验证脚本：只创建 / 启动自己的容器与文件，不删除任何既有内容。
set -u
DIR=/root/luban306-306
cd "$DIR" || exit 1

# 先把路由配置恢复到正常版（脚本可重复运行）
if [ -f backend.normal.map ]; then
  cp backend.normal.map backend.map
else
  cp backend.map backend.normal.map
fi

# 静态链接：nginx:alpine 是 musl，默认 CGO 二进制带 glibc 解释器会起不来
CGO_ENABLED=0 go build -o svc svc.go
CGO_ENABLED=0 go build -o client client.go
chmod +x svc client

start_or_create() {
  name="$1"; shift
  if docker ps -a --format '{{.Names}}' | grep -qx "$name"; then
    docker start "$name" >/dev/null
  else
    docker run -d --name "$name" "$@" >/dev/null
  fi
}

start_or_create luban306-v1 -p 18081:8080 --entrypoint /svc \
  -v "$DIR/svc:/svc:ro" nginx:1.27.5-alpine -version 1 -port 8080
start_or_create luban306-v2 -p 18082:8080 --entrypoint /svc \
  -v "$DIR/svc:/svc:ro" nginx:1.27.5-alpine -version 2 -port 8080
start_or_create luban306-nginx -p 18080:8080 \
  --add-host=host.docker.internal:host-gateway \
  -v "$DIR/nginx.conf:/etc/nginx/nginx.conf:ro" \
  -v "$DIR/backend.map:/etc/nginx/conf.d/backend.map" \
  nginx:1.27.5-alpine

for i in $(seq 1 30); do
  curl -sf http://127.0.0.1:18080/order/42 >/dev/null && break
  sleep 0.2
done

echo "### 正常：无版本头走 v1 ###"
curl -s http://127.0.0.1:18080/order/42
echo "### 正常：X-Api-Version=2 走 v2 ###"
curl -s -H 'X-Api-Version: 2' http://127.0.0.1:18080/order/42

echo "### 新客户端 tolerant 读 v2 ###"
./client -mode tolerant -header 2
echo "### 新客户端 tolerant 读 v1（缺字段用默认值） ###"
./client -mode tolerant -header ''
echo "### 失败①：旧客户端用 DisallowUnknownFields 读 v2 的新字段 ###"
./client -mode oldstrict -header 2
echo "### 失败②：nodefault 读 v1，静默算错钱 ###"
./client -mode nodefault -header ''

echo "### 失败③：v2 服务停止，网关返回 502 ###"
docker stop luban306-v2 >/dev/null
curl -s -o /dev/null -w 'HTTP %{http_code}\n' -H 'X-Api-Version: 2' http://127.0.0.1:18080/order/42
echo "### 恢复：重新启动 v2 ###"
docker start luban306-v2 >/dev/null
curl -s -H 'X-Api-Version: 2' http://127.0.0.1:18080/order/42

echo "### 故障注入：网关 map 写错请求头名 ###"
cp "$DIR/backend.wrong.map" "$DIR/backend.map"
docker exec luban306-nginx nginx -s reload 2>&1
sleep 1
curl -s -H 'X-Api-Version: 2' http://127.0.0.1:18080/order/42

echo "### 可退：全部回 v1 ###"
cp "$DIR/backend.rollback.map" "$DIR/backend.map"
docker exec luban306-nginx nginx -s reload 2>&1
sleep 1
curl -s -H 'X-Api-Version: 2' http://127.0.0.1:18080/order/42

echo "### 恢复：回到正常 map ###"
cp "$DIR/backend.normal.map" "$DIR/backend.map"
docker exec luban306-nginx nginx -s reload 2>&1
sleep 1
curl -s -H 'X-Api-Version: 2' http://127.0.0.1:18080/order/42

echo "### 环境 ###"
head -3 /etc/os-release
uname -m
go version
docker --version
docker exec luban306-nginx nginx -v 2>&1

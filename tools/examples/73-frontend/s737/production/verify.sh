#!/usr/bin/env bash
# 生产版验证脚本：起 nginx 1.27.4 容器，按指定配置量压缩与缓存头。
# 用法：bash verify.sh [nginx.conf|nginx.bad-gzip.conf|nginx.bad-cache.conf]
# 前置：本机有 docker，能拉到 nginx:1.27.4；端口 18080 空闲（可用 PORT=... 改）。
set -u
DIR=$(cd "$(dirname "$0")" && pwd)
PORT=${PORT:-18080}
CONF=${1:-nginx.conf}
JS=$(basename "$(ls "$DIR"/site/static/*.js)")
CSS=$(basename "$(ls "$DIR"/site/static/*.css)")

docker rm -f s737-nginx >/dev/null 2>&1 || true
# 启动前把配置拷进 /etc/nginx/nginx.conf，再在前台起 nginx；目录挂到 /conf 供回退演练换配置
docker run -d --name s737-nginx -p 127.0.0.1:${PORT}:8080 \
  -v "$DIR/site":/usr/share/nginx/html:ro \
  -v "$DIR":/conf:ro \
  nginx:1.27.4 sh -c "cp /conf/$CONF /etc/nginx/nginx.conf && nginx -g 'daemon off;'" >/dev/null
sleep 1

echo "== nginx: $(docker exec s737-nginx nginx -v 2>&1) | config: $CONF"
for path in /index.html "/static/$JS" "/static/$CSS"; do
  echo "-- $path"
  echo "   raw(no Accept-Encoding) wire=$(curl -s -m 5 -o /dev/null -w '%{size_download}' http://127.0.0.1:${PORT}$path)"
  echo "   gzip wire=$(curl -s -m 5 -H 'Accept-Encoding: gzip' -o /dev/null -w '%{size_download}' http://127.0.0.1:${PORT}$path)"
  echo "   encoding=$(curl -s -m 5 -I -H 'Accept-Encoding: gzip' http://127.0.0.1:${PORT}$path | tr -d '\r' | grep -i '^content-encoding' || echo none)"
  echo "   cache-control=$(curl -s -m 5 -I -H 'Accept-Encoding: gzip' http://127.0.0.1:${PORT}$path | tr -d '\r' | grep -i '^cache-control' || echo none)"
done
JS_ETAG=$(curl -s -m 5 -I "http://127.0.0.1:${PORT}/static/$JS" | tr -d '\r' | awk -F': ' 'tolower($1)=="etag"{print $2}')
HTML_ETAG=$(curl -s -m 5 -I "http://127.0.0.1:${PORT}/index.html" | tr -d '\r' | awk -F': ' 'tolower($1)=="etag"{print $2}')
echo "-- revalidate with ETag: js status=$(curl -s -m 5 -o /dev/null -w '%{http_code}' -H "If-None-Match: $JS_ETAG" "http://127.0.0.1:${PORT}/static/$JS") html status=$(curl -s -m 5 -o /dev/null -w '%{http_code}' -H "If-None-Match: $HTML_ETAG" "http://127.0.0.1:${PORT}/index.html")"
docker rm -f s737-nginx >/dev/null 2>&1 || true
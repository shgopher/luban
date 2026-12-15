#!/bin/bash
# 本机 Docker 复跑 9.4 生产版。默认结束即删本次自建容器；KEEP=1 保留。
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
NAME=luban194-edge
GOARCH_LOCAL=$(go env GOARCH)
WORK=/tmp/luban94-prod-$GOARCH_LOCAL

http() { curl --noproxy '*' "$@"; }
status() { http -s -D - -o /dev/null "$1" | tr -d '\r' | awk -F': ' 'tolower($1)=="x-cache-status"{print $2}'; }
count() { http -s "http://127.0.0.1:${PORT_A:-18081}/admin/count"; }
purge_edge() { docker exec "$NAME" sh -c "grep -rl 'static/app.js' /var/cache/nginx/$1 2>/dev/null | xargs -r rm -f"; }

mkdir -p "$WORK"
CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH_LOCAL" go build -trimpath -o "$WORK/origin" "$HERE/origin/main.go"

if docker ps -a --format '{{.Names}}' | grep -qx "$NAME"; then docker rm -f "$NAME" >/dev/null; fi
docker run -d --name "$NAME" \
  -p ${PORT_A:-18081}:8081 -p ${PORT_B:-18082}:8082 \
  -v "$HERE/nginx.conf:/etc/nginx/nginx.conf:ro" \
  -v "$HERE/start.sh:/start.sh:ro" \
  -v "$WORK/origin:/origin:ro" \
  nginx:1.27-alpine sh /start.sh >/dev/null

for i in 1 2 3 4 5 6 7 8 9 10; do
  if http -fsS http://127.0.0.1:${PORT_A:-18081}/admin/count >/dev/null 2>&1; then break; fi
  sleep 1
done

echo "== 镜像与版本 =="
docker inspect --format '{{index .Config.Image}} digest={{.Image}}' "$NAME"
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v1

echo
echo "== 场景一：先预热新 URL，再切流（正确顺序） =="
echo "预热 A：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.9f2c.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.9f2c.js | tr -d '\n')"
echo "预热 B：$(status http://127.0.0.1:${PORT_B:-18082}/static/app.9f2c.js) $(http -s http://127.0.0.1:${PORT_B:-18082}/static/app.9f2c.js | tr -d '\n')"
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v2 >/dev/null
echo "切流后首页：$(http -s http://127.0.0.1:${PORT_A:-18081}/ | tr -d '\n')"
echo "用户 A：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.9f2c.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.9f2c.js | tr -d '\n')"
echo "用户 B：$(status http://127.0.0.1:${PORT_B:-18082}/static/app.9f2c.js) $(http -s http://127.0.0.1:${PORT_B:-18082}/static/app.9f2c.js | tr -d '\n')"
count

echo
echo "== 场景二：先预热、后切源（反例：预热到旧内容） =="
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v4 >/dev/null
echo "源站还是 v4 时预热：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js | tr -d '\n')"
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v5 >/dev/null
echo "源站切到 v5 后用户：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js | tr -d '\n')"
echo "用户仍拿到旧内容，直到 TTL 到期或被刷新；count=$(count)"

echo
echo "== 场景三：同 URL 刷新只清一个边缘节点 =="
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v4 >/dev/null
http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js >/dev/null
http -s http://127.0.0.1:${PORT_B:-18082}/static/app.js >/dev/null
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v5 >/dev/null
echo "只清 edgeA 的缓存文件"
purge_edge edgeA
echo "A 刷新后首次：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js | tr -d '\n')"
echo "B 同时验证：  $(status http://127.0.0.1:${PORT_B:-18082}/static/app.js) $(http -s http://127.0.0.1:${PORT_B:-18082}/static/app.js | tr -d '\n')"
echo "这就是「刷新接口返回成功，但一个区域仍是旧内容」的现场"

echo
echo "== 场景四：软刷新兜底与可退 =="
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v6 >/dev/null
http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js >/dev/null
echo "先命中一次：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js)"
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/fail?on=1 >/dev/null
sleep 3
echo "TTL 到期 + 源站 503：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js) $(http -s -o /dev/null -w 'HTTP=%{http_code}' http://127.0.0.1:${PORT_A:-18081}/static/app.js)"
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/fail?on=0 >/dev/null
sleep 1
echo "源站恢复后再读：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js | tr -d '\n')"
http -sS http://127.0.0.1:${PORT_A:-18081}/admin/version?set=v4 >/dev/null
echo "回滚时先清旧副本："; purge_edge edgeA
echo "回滚后重新预热：$(status http://127.0.0.1:${PORT_A:-18081}/static/app.js) $(http -s http://127.0.0.1:${PORT_A:-18081}/static/app.js | tr -d '\n')"
count

echo
echo "== 源站日志（ORIGIN 行即回源次数） =="
docker logs "$NAME" 2>&1 | grep '^ORIGIN ' | tail -40

if [ "${KEEP:-0}" != "1" ]; then docker rm -f "$NAME" >/dev/null; fi

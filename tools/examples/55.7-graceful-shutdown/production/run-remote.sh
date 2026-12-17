#!/bin/sh
# 55.7 生产版验证：远程 Ubuntu 24.04.1 + Docker + nginx:1.27-alpine + alpine:3.20
# 只操作自建资源：luban557-* 容器与 luban557-net 网络；退出时清理。
set -u
BASE=${BASE:-/root/luban557-20261217}
PROD=$BASE/production
RAW=$BASE/raw
mkdir -p "$RAW"
NET=luban557-net
APP_IMG=alpine:3.20
NGINX_IMG=nginx:1.27-alpine
PORT=35791
URL="http://127.0.0.1:$PORT/work?ms=20"

cleanup() {
  docker rm -f luban557-old luban557-new luban557-nginx >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup
docker network create "$NET" >/dev/null

{
  date '+%F %T %Z'
  uname -a
  . /etc/os-release && echo "$PRETTY_NAME"
  docker version --format 'docker {{.Server.Version}}'
  docker image inspect "$NGINX_IMG" --format 'nginx image {{.Id}}' | cut -c1-30
  docker image inspect "$APP_IMG" --format 'alpine image {{.Id}}' | cut -c1-30
} > "$RAW/00-env.txt" 2>&1

docker run -d --name luban557-new --network "$NET" --entrypoint /app \
  -v "$PROD/bin/app:/app:ro" -e INSTANCE=new -e GRACE_WAIT=3s -e DRAIN_TIMEOUT=5s "$APP_IMG" >/dev/null
docker run -d --name luban557-old --network "$NET" --entrypoint /app \
  -v "$PROD/bin/app:/app:ro" -e INSTANCE=old -e GRACE_WAIT=3s -e DRAIN_TIMEOUT=5s "$APP_IMG" >/dev/null
mkdir -p "$PROD/nginx-conf"
cp "$PROD/nginx-old.conf" "$PROD/nginx-conf/active.conf"
docker run -d --name luban557-nginx --network "$NET" -p 127.0.0.1:$PORT:8080 \
  -v "$PROD/nginx-conf:/etc/nginx/conf.d:ro" "$NGINX_IMG" >/dev/null
sleep 1.5
if ! curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null; then
  echo "[nginx] 启动失败"; docker logs luban557-nginx 2>&1 | tail -5; exit 1
fi
echo "[nginx] healthz ok"

start_old() {
  docker rm -f luban557-old >/dev/null 2>&1 || true
  # $1: 环境变量参数串
  docker run -d --name luban557-old --network "$NET" --entrypoint /app \
    -v "$PROD/bin/app:/app:ro" $1 "$APP_IMG" >/dev/null
}
use_old_conf() {
  cp "$PROD/nginx-old.conf" "$PROD/nginx-conf/active.conf"
  docker exec luban557-nginx nginx -s reload >/dev/null 2>&1 || true
}
use_new_conf() {
  cp "$PROD/nginx-new.conf" "$PROD/nginx-conf/active.conf"
  docker exec luban557-nginx nginx -t 2>&1
  docker exec luban557-nginx nginx -s reload 2>&1
}
# 精确计时用 Docker API 直接发信号，避免 docker CLI 在负载高时启动慢把时间线拖偏。
dk_signal() { # $1=容器名 $2=信号（TERM/HUP）
  curl -s -o /dev/null --unix-socket /var/run/docker.sock -X POST "http://localhost/containers/$1/kill?signal=$2"
}
use_old_conf_fast() {
  cp "$PROD/nginx-old.conf" "$PROD/nginx-conf/active.conf"
  dk_signal luban557-nginx HUP
}
use_new_conf_fast() {
  cp "$PROD/nginx-new.conf" "$PROD/nginx-conf/active.conf"
  dk_signal luban557-nginx HUP
}

# ---------- A 优雅停机：等摘除 3s + 排空 ----------
echo "=== A 优雅停机（GRACE_WAIT=3.5s > D=3s，DRAIN_TIMEOUT=5s） ==="
start_old "-e INSTANCE=old -e GRACE_WAIT=3.5s -e DRAIN_TIMEOUT=5s"
use_old_conf_fast
sleep 0.5
"$PROD/bin/loadgen" -url "$URL" -every 50ms -duration 4200ms > "$RAW/01-graceful-loadgen.txt" 2>&1 &
LG=$!
sleep 0.6
{ echo "t=loadgen开始+600ms 发送 SIGTERM"; dk_signal luban557-old TERM; } > "$RAW/01-graceful-signal.txt"
sleep 3.0
{ echo "t=SIGTERM+3.0s nginx 切到 new（D 实测=3.0s）"; use_new_conf_fast; } >> "$RAW/01-graceful-signal.txt" 2>&1
wait $LG
sleep 0.8
docker logs luban557-old > "$RAW/01-graceful-app.log" 2>&1
docker inspect -f 'old_exit_code={{.State.ExitCode}}' luban557-old > "$RAW/01-graceful-exit.txt" 2>&1
echo "--- loadgen"; cat "$RAW/01-graceful-loadgen.txt"
echo "--- app 日志"; cat "$RAW/01-graceful-app.log"
echo "--- 退出码"; cat "$RAW/01-graceful-exit.txt"
echo "--- nginx reload"; cat "$RAW/01-graceful-signal.txt"

# ---------- B 反例：立刻退出（不等摘除、不排空） ----------
echo; echo "=== B 反例：NAIVE=1，收到 SIGTERM 立即 Close ==="
start_old "-e INSTANCE=old -e NAIVE=1 -e GRACE_WAIT=0s"
use_old_conf_fast
sleep 0.5
"$PROD/bin/loadgen" -url "$URL" -every 50ms -duration 4200ms > "$RAW/02-naive-loadgen.txt" 2>&1 &
LG=$!
sleep 0.6
{ echo "SIGTERM -> old"; dk_signal luban557-old TERM; } > "$RAW/02-naive-signal.txt" 2>&1
sleep 3.0
{ echo "t=SIGTERM+3.0s nginx 切到 new"; use_new_conf_fast; } >> "$RAW/02-naive-signal.txt" 2>&1
wait $LG
sleep 0.5
docker logs luban557-old > "$RAW/02-naive-app.log" 2>&1
docker inspect -f 'old_exit_code={{.State.ExitCode}}' luban557-old > "$RAW/02-naive-exit.txt" 2>&1
docker logs luban557-nginx 2>&1 | tail -4 > "$RAW/02-naive-nginx-error.txt"
echo "--- loadgen"; cat "$RAW/02-naive-loadgen.txt"
echo "--- app 日志"; cat "$RAW/02-naive-app.log"
echo "--- 退出码"; cat "$RAW/02-naive-exit.txt"
echo "--- nginx 错误日志末尾"; cat "$RAW/02-naive-nginx-error.txt"

# ---------- C 失败路径 1：宽限期不够（stop -t 1 → SIGKILL，退出码 137） ----------
echo; echo "=== C 失败路径 1：宽限期 1s < 等摘除 3s → SIGKILL 137 ==="
start_old "-e INSTANCE=old -e GRACE_WAIT=3.5s -e DRAIN_TIMEOUT=5s"
use_old_conf_fast
sleep 0.5
"$PROD/bin/loadgen" -url "$URL" -every 50ms -duration 4200ms > "$RAW/03-kill-loadgen.txt" 2>&1 &
LG=$!
sleep 0.6
docker stop -t 1 luban557-old > "$RAW/03-kill-stop.txt" 2>&1
sleep 1.9
{ echo "t=SIGTERM+~3s nginx 切到 new"; use_new_conf_fast; } >> "$RAW/03-kill-stop.txt" 2>&1
wait $LG
sleep 0.3
docker logs luban557-old > "$RAW/03-kill-app.log" 2>&1
docker inspect -f 'old_exit_code={{.State.ExitCode}} old_oom={{.State.OOMKilled}}' luban557-old > "$RAW/03-kill-exit.txt" 2>&1
echo "--- loadgen"; cat "$RAW/03-kill-loadgen.txt"
echo "--- app 日志"; cat "$RAW/03-kill-app.log"
echo "--- 退出码"; cat "$RAW/03-kill-exit.txt"
echo "--- docker stop"; cat "$RAW/03-kill-stop.txt"

# ---------- D 失败路径 2：排空超时截断在途请求 ----------
echo; echo "=== D 失败路径 2：DRAIN_TIMEOUT=100ms < 在途请求 1500ms ==="
start_old "-e INSTANCE=old -e GRACE_WAIT=500ms -e DRAIN_TIMEOUT=100ms"
use_old_conf_fast
sleep 0.5
sleep 0.5
curl -sS -o "$RAW/04-drain-body.txt" -w 'http_code=%{http_code}\n' "http://127.0.0.1:$PORT/work?ms=800" > "$RAW/04-drain-curl.txt" 2> "$RAW/04-drain-curl-err.txt" &
CURL=$!
sleep 0.1
docker kill -s TERM luban557-old >> "$RAW/04-drain-curl.txt" 2>&1
wait $CURL; echo "curl_rc=$?" >> "$RAW/04-drain-curl.txt"
sleep 0.5
docker logs luban557-old > "$RAW/04-drain-app.log" 2>&1
docker inspect -f 'old_exit_code={{.State.ExitCode}}' luban557-old > "$RAW/04-drain-exit.txt" 2>&1
echo "--- 慢请求客户端"; cat "$RAW/04-drain-curl.txt"; cat "$RAW/04-drain-curl-err.txt"
echo "--- app 日志"; cat "$RAW/04-drain-app.log"
echo "--- 退出码"; cat "$RAW/04-drain-exit.txt"

# ---------- E 可退：坏配置被 nginx -t 拦下，旧 worker 继续服务；恢复后 reload ----------
echo; echo "=== E 可退：坏配置拦下 → 恢复配置 reload ==="
start_old "-e INSTANCE=old -e GRACE_WAIT=3.5s -e DRAIN_TIMEOUT=5s"
use_old_conf_fast
sleep 0.5
{
  echo "--- 坏配置 nginx -t ---"
  cp "$PROD/nginx-bad.conf" "$PROD/nginx-conf/active.conf"
  docker exec luban557-nginx nginx -t 2>&1; echo "nginx_t_rc=$?"
  echo "--- 坏配置下 reload ---"
  docker exec luban557-nginx nginx -s reload 2>&1; echo "reload_rc=$?"
  sleep 0.3
  echo -n "坏配置下仍打到旧实例: "; curl -s -o /dev/null -w 'http=%{http_code}\n' "http://127.0.0.1:$PORT/work?ms=0"
  echo "--- 恢复原配置 nginx -t + reload ---"
  cp "$PROD/nginx-old.conf" "$PROD/nginx-conf/active.conf"
  docker exec luban557-nginx nginx -t 2>&1; echo "nginx_t_rc=$?"
  docker exec luban557-nginx nginx -s reload 2>&1; echo "reload_rc=$?"
  sleep 0.3
  echo -n "恢复后: "; curl -s -o /dev/null -w 'http=%{http_code}\n' "http://127.0.0.1:$PORT/work?ms=0"
} > "$RAW/05-rollback.txt" 2>&1
cat "$RAW/05-rollback.txt"

echo; echo "=== 清理自建容器与网络 ==="
cleanup
echo "done"

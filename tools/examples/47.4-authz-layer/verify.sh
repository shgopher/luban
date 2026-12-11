#!/usr/bin/env bash
# 47.4 生产版全部证据的复跑脚本：一条命令重建实验并打印真实输出。
#   ./verify.sh                 # 打印到终端
#   ./verify.sh > REPORT-prod.txt
# 依赖：Docker（nginx:1.27-alpine、alpine:3.20）、Go 1.24+、curl。
set -uo pipefail
cd "$(dirname "$0")"

NET=luban474
NGINX=nginx:1.27-alpine
ALPINE=alpine:3.20

say() { printf '\n===== %s =====\n' "$*"; }
cleanup() { docker rm -f auth474 backend474 nginx474 nginx474h nginx474d >/dev/null 2>&1; }
trap 'cleanup' EXIT

cleanup
docker network create "$NET" >/dev/null 2>&1

# Go 服务编成 linux 静态二进制，塞进 alpine 跑，避免容器里再装工具链
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/authsvc ./authsvc || exit 1
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/backend ./backend || exit 1

start_services() {
  docker run -d --name auth474 --network "$NET" -p 18181:8181 \
    -v "$PWD:/app" -w /app "$ALPINE" /app/bin/authsvc >/dev/null
  # GUARD=20：把「单实例并发上限」压到 20，好在几百并发里看出 429
  docker run -d --name backend474 --network "$NET" -p 18082:8082 -e GUARD=20 \
    -v "$PWD:/app" -w /app "$ALPINE" /app/bin/backend >/dev/null
  sleep 2
}

start_nginx() { # name  port  conf
  docker rm -f "$1" >/dev/null 2>&1
  docker run -d --name "$1" --network "$NET" -p "$2:8080" \
    -v "$PWD:/etc/nginx:ro" "$NGINX" nginx -c "/etc/nginx/$3" -g 'daemon off;' >/dev/null
  sleep 1.5
}

tok() { curl -s "http://127.0.0.1:18181/sign?u=$1&scope=order:read${2:-}"; }
mode() { curl -s "http://127.0.0.1:18181/mode?set=$1" >/dev/null; }
codes() { # url 次数 [额外 header...]
  local url=$1 n=$2; shift 2
  for _ in $(seq 1 "$n"); do
    curl -s -o /dev/null -w '%{http_code} ' "$@" "$url"
  done
  echo
}

start_services

say "环境"
docker version --format 'docker {{.Server.Version}}'
docker run --rm --entrypoint nginx "$NGINX" -v 2>&1
go version

say "1. 三种配置都能 nginx -t 通过"
for c in nginx.conf nginx-hardened.conf nginx-dryrun.conf; do
  printf '%-22s ' "$c"
  docker run --rm --network "$NET" --entrypoint nginx -v "$PWD:/etc/nginx:ro" \
    "$NGINX" -t -c "/etc/nginx/$c" 2>&1 | tail -1
done

start_nginx nginx474 18084 nginx.conf
TOKEN=$(tok alice)
BOB=$(tok bob)
EXPIRED=$(tok alice '&ttl=-1')

say "2. 认证：网关先验身份，再放行"
printf '无令牌            '; curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18084/api/order
printf '伪造签名          '; curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer x.y.z" http://127.0.0.1:18084/api/order
printf '过期令牌          '; curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $EXPIRED" http://127.0.0.1:18084/api/order
printf '合法令牌          '; curl -s -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18084/api/order
printf '客户端自报身份    '; curl -s -H "Authorization: Bearer $TOKEN" -H "X-User-Id: boss" http://127.0.0.1:18084/api/order
printf 'bob 去退 alice 的单 '; curl -s -o /dev/null -w '%{http_code}\n' -X POST -H "Authorization: Bearer $BOB" http://127.0.0.1:18084/api/order

say "3. 限流在认证之前：被限掉的请求根本不打认证服务"
docker rm -f auth474 >/dev/null 2>&1
docker run -d --name auth474 --network "$NET" -p 18181:8181 -v "$PWD:/app" -w /app "$ALPINE" /app/bin/authsvc >/dev/null
sleep 2; TOKEN=$(tok alice)
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
printf '发 10 个请求前： '; curl -s http://127.0.0.1:18181/stats
printf '10 个请求的结果： '; codes http://127.0.0.1:18084/api/order 10 -H "Authorization: Bearer $TOKEN"
printf '发 10 个请求后： '; curl -s http://127.0.0.1:18181/stats

say "4. 网关粗限流：按 IP 5r/s + burst 5（新起容器，桶是空的）"
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
printf '连打 12 次： '; codes http://127.0.0.1:18084/api/order 12 -H "Authorization: Bearer $TOKEN"
printf '第 13 次完整响应头：\n'
curl -s -D- -o /dev/null -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18084/api/order

say "5. 把限流键换成「认证之后才有」的身份：键为空"
printf '/wrong/ 不带 X-User-Id，10 次： '
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
codes http://127.0.0.1:18084/wrong/order 10 -H "Authorization: Bearer $TOKEN"
printf '/wrong/ 同一个 X-User-Id=u1，10 次： '
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
codes http://127.0.0.1:18084/wrong/order 10 -H "Authorization: Bearer $TOKEN" -H "X-User-Id: u1"
printf '/wrong/ 每次换一个 X-User-Id（客户端自选键）： '
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
for i in $(seq 1 10); do
  curl -s -o /dev/null -w '%{http_code} ' -H "Authorization: Bearer $TOKEN" -H "X-User-Id: u$i" http://127.0.0.1:18084/wrong/order
done; echo

say "6. 失败路径 A：认证服务自己 500"
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
mode 500
printf '基线配置： '; curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18084/api/order
start_nginx nginx474h 18085 nginx-hardened.conf; TOKEN=$(tok alice)
printf '加固配置： '; curl -s -D- -o /dev/null -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18085/api/order | head -1
curl -s -D- -o /dev/null -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18085/api/order | grep -i retry-after
mode ok

say "7. 失败路径 B：认证服务被下游拖到 3s（网关 1s 超时）"
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
mode slow
/usr/bin/time -p curl -s -o /dev/null -w '基线配置： %{http_code} 耗时 %{time_total}s\n' \
  -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18084/api/order 2>&1 | grep -v '^real\|^user\|^sys'
start_nginx nginx474h 18085 nginx-hardened.conf; TOKEN=$(tok alice)
curl -s -o /dev/null -w '加固配置： %{http_code} 耗时 %{time_total}s\n' \
  -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18085/api/order
mode ok

say "8. 失败路径 C：认证服务直接不可达（停容器）"
start_nginx nginx474 18084 nginx.conf; TOKEN=$(tok alice)
start_nginx nginx474h 18085 nginx-hardened.conf
docker stop auth474 >/dev/null
printf '基线配置： '; curl -s -o /dev/null -w '%{http_code} 耗时 %{time_total}s\n' -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18084/api/order
printf '加固配置： '; curl -s -o /dev/null -w '%{http_code} 耗时 %{time_total}s\n' -H "Authorization: Bearer $TOKEN" http://127.0.0.1:18085/api/order
printf '认证挂了想 reload 看看：\n'
docker exec nginx474 nginx -t 2>&1 | head -2
printf '容器日志里的直接原因：\n'
docker logs nginx474 2>&1 | grep -i 'upstream timed out\|connect() failed' | tail -1
docker start auth474 >/dev/null; sleep 2; mode ok

say "9. 服务层并发闸门：GUARD=20，100 个并发打一个 300ms 的慢接口"
docker rm -f backend474 >/dev/null 2>&1
docker run -d --name backend474 --network "$NET" -p 18082:8082 -e GUARD=20 \
  -v "$PWD:/app" -w /app "$ALPINE" /app/bin/backend >/dev/null
sleep 2
printf '并发 100 打 200 次（直连服务，绕开网关）：\n'
seq 1 200 | xargs -P 100 -I{} curl -s -o /dev/null -w '%{http_code}\n' \
  -H "X-User-Id: alice" "http://127.0.0.1:18082/api/order?slow=1" | sort | uniq -c
printf '服务自己的计数： '; curl -s http://127.0.0.1:18082/stats

say "10. 可退：limit_req_dry_run 只记日志不拒绝（灰度 / 止血）"
start_nginx nginx474d 18086 nginx-dryrun.conf; TOKEN=$(tok alice)
printf '连打 12 次： '; codes http://127.0.0.1:18086/api/order 12 -H "Authorization: Bearer $TOKEN"
printf '容器日志里的 dry run 记录：\n'
docker logs nginx474d 2>&1 | grep 'dry run' | tail -2

say "11. 原理版：一次身份校验的成本（go run ./bench）"
go run ./bench

say "完成"

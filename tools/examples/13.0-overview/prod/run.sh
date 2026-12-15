#!/usr/bin/env bash
# 远程 Ubuntu 上的五道闸演示。只在自己的目录里建文件、起停自己起的服务。
set -u
cd "$(dirname "$0")"

code() { curl -s --noproxy '*' -o /dev/null -w '%{http_code}' "$@"; }
OLD='X-Api-Key: luban130-old-key-0123456789'
NEW='X-Api-Key: luban130-new-key-0123456789'

go build -o server server.go || exit 1

echo '== 0 基线闸门：坏配置必须拒绝启动 =='
./server -config config.loose.env; echo "loose exit=$?"
./server -config config.wild.env; echo "wild exit=$?"

echo '== 1 减面：只绑回环，公网地址不可达 =='
./server -config config.good.env > srv.good.log 2>&1 &
PID=$!
PID2=''
trap 'kill "$PID" 2>/dev/null || true; if [ -n "$PID2" ]; then kill "$PID2" 2>/dev/null || true; fi' EXIT
for _ in $(seq 1 40); do
  c=$(code http://127.0.0.1:18080/health)
  [ "$c" = '200' ] && break
  sleep 0.1
done
printf 'startup: '; grep '^listening' srv.good.log | head -1
printf 'socket:  '; ss -ltn | awk '$4 ~ /18080/ {print $4}'
c=$(code --max-time 3 http://189.24.91.75:18080/health); rc=$?
printf 'public:  code=%s exit=%s\n' "$c" "$rc"
printf 'loopback: code=%s\n' "$(code http://127.0.0.1:18080/health)"

echo '== 2 抗量：同一凭证第 4 次被限流 =='
printf 'rate: '
for _ in 1 2 3 4; do printf '%s ' "$(code -H "$OLD" 'http://127.0.0.1:18080/query?q=ok')"; done
echo

echo '== 3 检查与凭证：内容载荷、缺凭证、新凭证 =='
curl -s --noproxy '*' -o /dev/null -D h1.txt -w 'waf:     code=%{http_code}\n' -H "$NEW" 'http://127.0.0.1:18080/query?q=union%20select'
grep -i '^X-Block-Reason' h1.txt | tr -d '\r'
curl -s --noproxy '*' -o /dev/null -D h2.txt -w 'no-key:  code=%{http_code}\n' 'http://127.0.0.1:18080/query?q=ok'
grep -i '^X-Block-Reason' h2.txt | tr -d '\r'
printf 'new-key: code=%s\n' "$(code -H "$NEW" 'http://127.0.0.1:18080/query?q=ok')"

echo '== 4 凭证轮换：同一客户端换钥匙，配置不同结果相反 =='
./server -config config.rotate.env > srv.rotate.log 2>&1 &
PID2=$!
for _ in $(seq 1 40); do
  c=$(code http://127.0.0.1:18083/health)
  [ "$c" = '200' ] && break
  sleep 0.1
done
printf 'overlap: code=%s\n' "$(code -H "$NEW" 'http://127.0.0.1:18080/query?q=ok')"
printf 'rotated: code=%s\n' "$(code -H "$OLD" 'http://127.0.0.1:18083/query?q=ok')"

echo '== 5 可退：修回权限与配置，先做启动前自检 =='
chmod 600 config.loose.env
./server -config config.loose.env -check-only; echo "rollback exit=$?"
printf 'final: code=%s\n' "$(code http://127.0.0.1:18080/health)"

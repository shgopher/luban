#!/usr/bin/env bash
# 两级真实反向代理 + Go 后端：XFF 信任、CORS、重定向与逐跳头。
# 只启动本脚本自己的进程；退出时只结束这些 PID，不碰机器上其它服务。
set -u

DIR="$(cd "$(dirname "$0")" && pwd)"
WORK="$(mktemp -d)"
BIN="$WORK/server"
BASE="http://127.0.0.1:38091"
PIDS=""

go build -o "$BIN" "$DIR/server.go"

cleanup() {
  for pid in $PIDS; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT

start_backend() {
  TRUST_HOPS="$1" "$BIN" -role=backend -listen=127.0.0.1:38093 >"$WORK/backend-$1.log" 2>&1 &
  BACKEND=$!
  PIDS="$PIDS $BACKEND"
}

start_backend 1
"$BIN" -role=proxy -listen=127.0.0.1:38092 -upstream=127.0.0.1:38093 -proto=https >"$WORK/proxy2.log" 2>&1 &
P2=$!
PIDS="$PIDS $P2"
"$BIN" -role=proxy -listen=127.0.0.1:38091 -upstream=127.0.0.1:38092 >"$WORK/proxy1.log" 2>&1 &
P1=$!
PIDS="$PIDS $P1"

for _ in 1 2 3 4 5 6 7 8 9 10; do
  if curl --noproxy '*' -fsS "$BASE/who" >/dev/null 2>&1; then break; fi
  sleep 0.2
done

printf '\n[1] 直连后端：没有入口终结，XFP 为空，绝对 URL 按 http 生成\n'
curl --noproxy '*' -sS "http://127.0.0.1:38093/who"

printf '\n[2] 走两级代理：信 1 跳；客户端伪造 XFF，逐跳头带 secret\n'
curl --noproxy '*' -sS -H 'X-Forwarded-For: 8.8.8.8' -H 'Connection: X-Trace-Hop' -H 'X-Trace-Hop: secret' "$BASE/who"

printf '\n[3] 把 TRUST_HOPS 改成 2（错误配置）：同一请求解析到伪造 IP\n'
kill "$BACKEND" 2>/dev/null || true
wait "$BACKEND" 2>/dev/null || true
start_backend 2
for _ in 1 2 3 4 5 6 7 8 9 10; do
  if curl --noproxy '*' -fsS "$BASE/who" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl --noproxy '*' -sS -H 'X-Forwarded-For: 8.8.8.8' "$BASE/who"

printf '\n[4] 回滚 TRUST_HOPS=1：再次解析回真实客户端\n'
kill "$BACKEND" 2>/dev/null || true
wait "$BACKEND" 2>/dev/null || true
start_backend 1
for _ in 1 2 3 4 5 6 7 8 9 10; do
  if curl --noproxy '*' -fsS "$BASE/who" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl --noproxy '*' -sS -H 'X-Forwarded-For: 8.8.8.8' "$BASE/who"

printf '\n[5] CORS 白名单命中：带凭证的具体 Origin\n'
curl --noproxy '*' -sS -i -H 'Origin: https://app.example.test' "$BASE/cors?mode=safe" | grep -Ei '^(HTTP/|Access-Control-|Vary:|path=)'

printf '\n[6] CORS 白名单未命中：响应里没有 Allow-Origin\n'
curl --noproxy '*' -sS -i -H 'Origin: https://evil.test' "$BASE/cors?mode=safe" | grep -Ei '^(HTTP/|Access-Control-|Vary:|path=)'

printf '\n[7] CORS 预检：PUT + X-Token 命中白名单\n'
curl --noproxy '*' -sS -i -X OPTIONS -H 'Origin: https://app.example.test' -H 'Access-Control-Request-Method: PUT' -H 'Access-Control-Request-Headers: X-Token' "$BASE/cors?mode=safe" | grep -Ei '^(HTTP/|Access-Control-|Vary:)'

printf '\n[8] 通配 + 凭证：浏览器判定拒绝\n'
curl --noproxy '*' -sS "$BASE/cors-check?mode=wildcard&origin=https%3A%2F%2Fapp.example.test&cred=true"

printf '\n[9] 反射任意 Origin：浏览器放行，但服务端没有鉴权\n'
curl --noproxy '*' -sS "$BASE/cors-check?mode=reflect&origin=https%3A%2F%2Fevil.test&cred=true"

printf '\n[10] 302 应答头：POST 请求临时跳转\n'
curl --noproxy '*' -sS -i -X POST "$BASE/go-302" | grep -Ei '^(HTTP/|Location:)'

printf '\n[11] POST 经 302 落地：方法变成 GET\n'
curl --noproxy '*' -sS -L -d 'k=v' "$BASE/go-302"

printf '\n[12] POST 经 307 落地：方法保持 POST\n'
curl --noproxy '*' -sS -L -d 'k=v' "$BASE/go-307"

printf '\n[13] 两段跳转链 302 → 307：最终方法变成 GET\n'
curl --noproxy '*' -sS -L -d 'k=v' "$BASE/chain"

printf '\n[14] 其余状态码方法账\n'
for code in 301 303 308; do
  curl --noproxy '*' -sS -L -d "k=$code" "$BASE/go-$code"
done

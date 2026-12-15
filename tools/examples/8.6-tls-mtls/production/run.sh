#!/bin/bash
# 8.6 生产版：真实 crypto/tls 服务端 + 真实客户端校验证书链、SNI、mTLS、会话复用与失败路径。
# 只在本机或远程自建目录里起进程；退出时杀掉自己起的进程，不碰其它对象。
set -u
DIR="$(cd "$(dirname "$0")" && pwd)"
PORT="${PORT:-19460}"
HOST=127.0.0.1
PID=""
GO=${GO:-go}
SRV="$DIR/tls86-server"
CLI="$DIR/tls86-client"
RES="$DIR/tls86-resume"

cleanup() {
  if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null; wait "$PID" 2>/dev/null
  fi
}
trap cleanup EXIT

cd "$DIR" || exit 1
$GO build -o "$SRV" server.go || exit 1
$GO build -o "$CLI" client.go || exit 1
$GO build -o "$RES" resume.go || exit 1

start() { # start <cert> <key> [args...]
  local cert="$1" key="$2"; shift 2
  "$SRV" -addr "$HOST:$PORT" -cert "$cert" -key "$key" "$@" >"$DIR/srv.log" 2>&1 &
  PID=$!
  sleep 0.6
}
stop() { cleanup; PID=""; }
c() { "$CLI" -addr "$HOST:$PORT" "$@" 2>&1; }

echo "===== 环境 ====="
$GO version
$(dirname "$($GO env GOROOT)")/bin/go version >/dev/null 2>&1 || true
echo "端口 ${PORT}，日期 $(date -u '+%Y-%m-%d %H:%M UTC')"

echo
echo "===== 场景 1：完整链 + TLS 1.3（叶+中间一起下发）===="
start fullchain.pem leaf.key
c
stop

echo
echo "===== 场景 2：TLS 1.2 完整握手 ====="
start fullchain.pem leaf.key -tls12
c
stop

echo
echo "===== 场景 3：会话复用（两次连接共用缓存）===="
start fullchain.pem leaf.key
"$RES" -addr "$HOST:$PORT" 2>&1
stop

echo
echo "===== 场景 4：中间证书缺失（只下发叶）===="
start leafonly.pem leaf.key
c
echo "客户端退出码："; c >/dev/null 2>&1; echo "$?"
stop

echo
echo "===== 场景 5：证书过期 ====="
start expiredchain.pem expired.key
c
stop

echo
echo "===== 场景 6：SNI 不匹配（servername=wrong.example.test）===="
start fullchain.pem leaf.key
c -servername wrong.example.test
stop

echo
echo "===== 场景 7：关掉校验（InsecureSkipVerify）的风险演示 ====="
start fullchain.pem leaf.key
c -nocertcheck | head -2
stop

echo
echo "===== 场景 8：mTLS——不带客户端证书 ====="
start fullchain.pem leaf.key -mtls
c
stop

echo
echo "===== 场景 9：mTLS——带正确客户端证书 ====="
start fullchain.pem leaf.key -mtls
c -clientcert
stop

echo
echo "===== 场景 10：回滚（去掉 -mtls，恢复单向 TLS）===="
start fullchain.pem leaf.key
c
stop

echo
echo "===== 完成：所有场景均为真实回显，证书日期固定 ====="

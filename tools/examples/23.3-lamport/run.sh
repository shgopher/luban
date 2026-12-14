#!/bin/sh
# 用法：sh run.sh > raw-local.txt      （本机）
#       ssh root@host 'sh -s' < run.sh > raw-remote.txt   （远程）
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/luban233.XXXXXX")
P1=38081
P2=38082
B1="http://127.0.0.1:$P1"
B2="http://127.0.0.1:$P2"
(cd "$ROOT/production" && go build -o "$BIN_DIR/lamport233" .)

pid1=""
pid2=""
stop_pair() {
  if [ -n "$pid1" ]; then kill "$pid1" 2>/dev/null || true; fi
  if [ -n "$pid2" ]; then kill "$pid2" 2>/dev/null || true; fi
  if [ -n "$pid1" ]; then wait "$pid1" 2>/dev/null || true; fi
  if [ -n "$pid2" ]; then wait "$pid2" 2>/dev/null || true; fi
  pid1=""
  pid2=""
}
trap 'stop_pair' EXIT INT TERM

wait_ready() {
  i=0
  while [ "$i" -lt 30 ]; do
    if curl --noproxy '*' -fsS "http://127.0.0.1:$1/clock" >/dev/null 2>&1; then return 0; fi
    i=$((i + 1))
    sleep 0.2
  done
  echo "server on port $1 not ready" >&2
  exit 1
}

start_pair() {
  tag=$1
  f1=$2
  f2=$3
  "$BIN_DIR/lamport233" -id=p1 -addr=":$P1" -peer="$B2" \
    -state="$BIN_DIR/state-p1-$tag.json" $f1 > "$BIN_DIR/p1-$tag.log" 2>&1 &
  pid1=$!
  "$BIN_DIR/lamport233" -id=p2 -addr=":$P2" \
    -state="$BIN_DIR/state-p2-$tag.json" $f2 > "$BIN_DIR/p2-$tag.log" 2>&1 &
  pid2=$!
  wait_ready "$P1"
  wait_ready "$P2"
}

show() { sed "s|$BIN_DIR|<work>|g" "$1"; }
post() { curl --noproxy '*' -sS -X POST "$1"; echo; }
get()  { curl --noproxy '*' -sS "$1"; echo; }

echo "### 环境"
go version
uname -sr
printf 'go env: '; (cd "$ROOT/production" && go env GOOS GOARCH) | tr '\n' ' '; echo

echo
echo "### S1 正常：p1 发消息给 p2，时钟头被透传"
start_pair normal "" ""
post "$B1/local?event=a"
post "$B1/send?event=b&peer_event=c"
post "$B2/local?event=d"
get "$B2/clock"
echo "--- p1.log ---"; show "$BIN_DIR/p1-normal.log"
echo "--- p2.log ---"; show "$BIN_DIR/p2-normal.log"
stop_pair

echo
echo "### S2 失败路径一：网关吞掉 X-Lamport-Clock，接收方照单全收"
start_pair missing "-drop-header" ""
post "$B1/local?event=a"
post "$B1/send?event=b&peer_event=c"
post "$B2/local?event=d"
get "$B2/clock"
echo "--- p1.log ---"; show "$BIN_DIR/p1-missing.log"
echo "--- p2.log ---"; show "$BIN_DIR/p2-missing.log"
stop_pair

echo
echo "### S3 失败路径一（收紧）：p2 开 -enforce，缺头直接 400"
start_pair enforce "-drop-header" "-enforce"
post "$B1/local?event=a"
post "$B1/send?event=b&peer_event=c"
get "$B2/clock"
echo "--- p2.log ---"; show "$BIN_DIR/p2-enforce.log"
stop_pair

echo
echo "### S4 失败路径二：无 causal 往来的两台机器各加一次，拿到相同值"
start_pair concurrent "" ""
post "$B1/local?event=x"
post "$B2/local?event=y"
get "$B1/clock"
get "$B2/clock"
echo "--- p1.log ---"; show "$BIN_DIR/p1-concurrent.log"
echo "--- p2.log ---"; show "$BIN_DIR/p2-concurrent.log"
stop_pair

echo
echo "### S5 失败路径三：不带 -state，进程重启后计数归零"
"$BIN_DIR/lamport233" -id=p1 -addr=":$P1" > "$BIN_DIR/p1-nostate1.log" 2>&1 &
pid1=$!
wait_ready "$P1"
post "$B1/local?event=a"
kill "$pid1" 2>/dev/null || true
wait "$pid1" 2>/dev/null || true
pid1=""
"$BIN_DIR/lamport233" -id=p1 -addr=":$P1" > "$BIN_DIR/p1-nostate2.log" 2>&1 &
pid1=$!
wait_ready "$P1"
post "$B1/local?event=b"
echo "--- 第一次启动 ---"; show "$BIN_DIR/p1-nostate1.log"
echo "--- 重启之后 ---"; show "$BIN_DIR/p1-nostate2.log"
stop_pair

echo
echo "### S6 可退：p1 开 -dryrun，只打印不发消息、不改状态"
start_pair dryrun "-dryrun" ""
post "$B1/send?event=z&peer_event=w"
get "$B1/clock"
get "$B2/clock"
echo "--- p1.log ---"; show "$BIN_DIR/p1-dryrun.log"
stop_pair

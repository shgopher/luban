#!/bin/sh
# 生产版：真实 net/http/pprof 服务，抓五种 profile + 两条失败路径 + 可退。
# 只在本机 127.0.0.1:6060 起进程；结束时 kill 自己启动的 PID，不删任何文件。
set -eu
cd "$(dirname "$0")"
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy
export NO_PROXY='127.0.0.1,localhost' no_proxy='127.0.0.1,localhost'
CURL() { curl --noproxy '*' -s "$@"; }
go build -o /tmp/luban155-server server.go

start_server() {
  BLOCK_RATE="$1" /tmp/luban155-server >/tmp/luban155-server.log 2>&1 &
  PID=$!
  i=0
  while [ "$i" -lt 50 ]; do
    if CURL -o /dev/null 'http://127.0.0.1:6060/debug/pprof/'; then return 0; fi
    i=$((i + 1)); sleep 0.1
  done
  echo "server not ready"; exit 1
}

stop_server() {
  kill "$PID" 2>/dev/null || true
  wait "$PID" 2>/dev/null || true
}

echo '$ head -1 /tmp/luban155-server.log'
start_server 0
head -1 /tmp/luban155-server.log

echo
echo '# 失败路径 1：block/mutex 采样率默认 0，抓到的 profile 是空的'
echo '$ curl .../debug/pprof/block → go tool pprof -top'
CURL -o /tmp/luban155-block0.pb.gz 'http://127.0.0.1:6060/debug/pprof/block'
go tool pprof -top -nodecount=5 /tmp/luban155-block0.pb.gz 2>&1 || true

echo
echo '# 无鉴权：任何人只要能连到这个端口，就能拿走调用栈'
echo '$ curl -o /dev/null -w http_code http://127.0.0.1:6060/debug/pprof/heap'
CURL -o /dev/null -w 'http_code=%{http_code}\n' 'http://127.0.0.1:6060/debug/pprof/heap'
stop_server

echo
echo '# 打开采样率后重起：SetBlockProfileRate(1) + SetMutexProfileFraction(1)'
start_server 1
sleep 2
echo '$ curl .../debug/pprof/profile?seconds=3 → go tool pprof -top'
CURL -o /tmp/luban155-cpu.pb.gz 'http://127.0.0.1:6060/debug/pprof/profile?seconds=3'
go tool pprof -top -nodecount=8 /tmp/luban155-cpu.pb.gz 2>&1 | head -14

echo
echo '$ curl .../debug/pprof/heap → alloc_space / inuse_space'
CURL -o /tmp/luban155-heap.pb.gz 'http://127.0.0.1:6060/debug/pprof/heap'
go tool pprof -top -nodecount=5 -sample_index=alloc_space /tmp/luban155-heap.pb.gz 2>&1 | head -12
echo
go tool pprof -top -nodecount=5 -sample_index=inuse_space /tmp/luban155-heap.pb.gz 2>&1 | head -12

echo
echo '$ curl .../debug/pprof/block → go tool pprof -top'
CURL -o /tmp/luban155-block1.pb.gz 'http://127.0.0.1:6060/debug/pprof/block'
go tool pprof -top -nodecount=6 /tmp/luban155-block1.pb.gz 2>&1 | head -12

echo
echo '$ curl .../debug/pprof/mutex → go tool pprof -top'
CURL -o /tmp/luban155-mutex1.pb.gz 'http://127.0.0.1:6060/debug/pprof/mutex'
go tool pprof -top -nodecount=6 /tmp/luban155-mutex1.pb.gz 2>&1 | head -12

echo
echo '$ curl .../debug/pprof/goroutine?debug=1 | head -8'
CURL 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=1' | head -8

echo
echo '# 可退：停掉进程，采样率随进程消失；再次启动默认回到 0'
stop_server
start_server 0
head -1 /tmp/luban155-server.log
stop_server

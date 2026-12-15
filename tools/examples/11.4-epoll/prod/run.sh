#!/bin/sh
# 11.4 生产版：在 Linux 上真编译、真跑 epoll echo 服务器的全部路径。
# 用法：sh run.sh <port>   例：sh run.sh 18084
# 前置：gcc（目标技术 epoll 是 Linux 系统调用，C 是其宿主语言，Go 不直接暴露 epoll）、go。
# 只监听 127.0.0.1，只操作本脚本自己启动的进程，结束时按 PID kill（可退）。
# 不做任何 rm：所有产物留在当前目录，进程退出方式为 kill 自启 PID。
set -u
PORT=${1:-18084}
PORT_ET=$((PORT + 1))
cd "$(dirname "$0")" || exit 1

echo "== 环境 =="
gcc --version | head -1
go version
echo "port=$PORT (echo) port_et=$PORT_ET (et_once)"

echo ""
echo "== 编译 =="
gcc -O2 -std=gnu11 -Wall -o epoll_echo epoll_echo.c && echo "epoll_echo: OK"
gcc -O2 -std=gnu11 -Wall -o et_once et_once.c && echo "et_once: OK"
gcc -O2 -std=gnu11 -Wall -o epperm epperm.c && echo "epperm: OK"

echo ""
echo "== 路径1-3：正确 ET 骨架的 echo 服务器 =="
./epoll_echo "$PORT" >raw/echo.log 2>&1 &
PID_ECHO=$!
sleep 1
(cd client && go run . "$PORT")
kill "$PID_ECHO" 2>/dev/null
wait "$PID_ECHO" 2>/dev/null

echo ""
echo "== 路径4：ET 只 read 一次 → 大包挂死（客户端 3 秒超时） =="
./et_once "$PORT_ET" >raw/etonce.log 2>&1 &
PID_ET=$!
sleep 1
(cd client && go run . "$PORT_ET" 2>&1) | sed -n '1,2p'
kill "$PID_ET" 2>/dev/null
wait "$PID_ET" 2>/dev/null

echo ""
echo "== 路径5：普通文件加入 epoll → EPERM =="
printf 'not a socket\n' > raw/plain.txt
./epperm raw/plain.txt

echo ""
echo "== 可退：进程已按 PID 停止 =="
if kill -0 "$PID_ECHO" 2>/dev/null; then echo "echo 仍在运行（异常）"; else echo "echo PID=$PID_ECHO 已停止"; fi
if kill -0 "$PID_ET" 2>/dev/null; then echo "et_once 仍在运行（异常）"; else echo "et_once PID=$PID_ET 已停止"; fi
